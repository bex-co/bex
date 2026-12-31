import { describe, it, expect, vi, beforeEach } from "vitest";
import type { ReactNode } from "react";
import { cleanup, render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { CombinedGraphQLErrors } from "@apollo/client/errors";
import {
  RouterProvider,
  createRouter,
  createRootRoute,
  createRoute,
  createMemoryHistory,
  type RouteComponent,
} from "@tanstack/react-router";
import { BlueprintsPage } from "@/features/blueprints/pages/blueprints-page";
import { Route as LayoutRoute } from "../blueprints.$blueprintId";
import { Route as IndexRoute } from "../blueprints.$blueprintId.index";
import { Route as ResourcesRoute } from "../blueprints.$blueprintId.resources";
import { Route as SyncsRoute } from "../blueprints.$blueprintId.syncs";
import { Route as SyncRoute } from "../blueprints.$blueprintId.sync.$syncId";
import { Route as HandedOverSyncRoute } from "../blueprints.$blueprintId.sync.index";
import { Route as SettingsRoute } from "../blueprints.$blueprintId.settings";
import type {
  BlueprintSyncDetailView,
  BlueprintSyncView,
  BlueprintView,
} from "@/features/blueprints/types";
import { manualEnvVarKey } from "@/features/blueprints/lib/manual-env-var";
import type { PlanBlueprintSyncResult } from "@/features/blueprints/hooks/use-plan-blueprint-sync";
import type {
  BlueprintUpdate,
  BlueprintUpdateResult,
} from "@/features/blueprints/hooks/use-update-blueprint";
import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";
import {
  CREATE_REASON,
  mockCapabilities,
  viewerCapabilities,
} from "@/test/mocks/capabilities";
import { datastoreHeaderGeometry } from "@/test/datastore-pages";
import { BlueprintSyncPageSkeleton } from "@/common/components/route-skeletons";
import { useMoveDisabled } from "@/features/projects/lib/move-disabled";
import type { ServiceView } from "@/features/services/types";
import type { DatabaseView } from "@/features/databases/types";
import type { KeyValueView } from "@/features/keyvalue/types";
import type { BuildSourceView } from "@/features/build-sources/types";
import type { EnvGroupView } from "@/features/env-groups/types";

// The page's own chrome is the shell's; a Blueprint's pages render inside it.
vi.mock("@/common/components/dashboard-layout", () => ({
  DashboardLayout: ({ children }: { children: ReactNode }) => (
    <main>{children}</main>
  ),
}));

// --- list hook mock ---
const blueprintsState: {
  blueprints: BlueprintView[];
  loading: boolean;
  error: Error | undefined;
  refetch: () => Promise<unknown>;
} = {
  blueprints: [],
  loading: false,
  error: undefined,
  refetch: vi.fn(async () => undefined),
};
vi.mock("@/features/blueprints/hooks/use-blueprints", () => ({
  useBlueprints: () => blueprintsState,
}));

// --- detail hook mock ---
const blueprintDetailState: {
  blueprint: BlueprintView | null;
  loading: boolean;
  error: Error | undefined;
  refetch: () => void;
} = { blueprint: null, loading: false, error: undefined, refetch: vi.fn() };

vi.mock("@/features/blueprints/hooks/use-blueprint", () => ({
  useBlueprint: () => blueprintDetailState,
}));

// --- Manual sync's plan (w3/m678) ---
const plan = vi.fn(async (): Promise<PlanBlueprintSyncResult> => ({
  status: "planned",
  syncId: "exe-planned",
}));
vi.mock("@/features/blueprints/hooks/use-plan-blueprint-sync", () => ({
  usePlanBlueprintSync: () => ({ plan, busy: false }),
}));

// --- one sync's read (w3/m678) ---
const approve = vi.fn(async () => undefined);
const blueprintSyncState: {
  sync: BlueprintSyncDetailView | null;
  loading: boolean;
  error: Error | undefined;
  approving: boolean;
  approveError: string | null;
} = {
  sync: null,
  loading: false,
  error: undefined,
  approving: false,
  approveError: null,
};
const readSync = vi.fn();
vi.mock("@/features/blueprints/hooks/use-blueprint-sync", async (orig) => ({
  ...(await orig<
    typeof import("@/features/blueprints/hooks/use-blueprint-sync")
  >()),
  useBlueprintSync: (blueprintId: string, syncId: string) => {
    readSync(blueprintId, syncId);
    return { ...blueprintSyncState, refetch: vi.fn(), approve };
  },
}));

// --- validate hook stub (used by ValidatePanel inside detail page) ---
vi.mock("@/features/blueprints/hooks/use-validate-blueprint", () => ({
  useValidateBlueprint: () => ({
    validate: vi.fn(async () => null),
    result: null,
    loading: false,
  }),
}));

// --- commit-pinned file read stub (used by BlueprintErrorFile, w3/m719) ---
vi.mock("@/features/blueprints/hooks/use-blueprint-file-at-commit", () => ({
  useBlueprintFileAtCommit: () => ({ manifest: null, loading: false }),
}));

// --- GitHub connect action stub (used by BlueprintResourcesPage, w3/143) ---
const connectGit = vi.fn(async () => undefined);
vi.mock("@/features/git/hooks/use-connect-git", () => ({
  useConnectGitAccount: () => ({ connect: connectGit, busy: false }),
}));

// --- update hook stub ---
const update = vi.fn(
  async (
    _id: string,
    _fields: BlueprintUpdate,
  ): Promise<BlueprintUpdateResult> => ({ ok: true }),
);
vi.mock("@/features/blueprints/hooks/use-update-blueprint", () => ({
  useUpdateBlueprint: () => ({ update, busy: false }),
}));

// --- live Blueprint Name uniqueness check stub (w3/140) ---
const nameExistsState = { taken: false, checking: false };
const checkBlueprintName = vi.fn();
vi.mock("@/features/blueprints/hooks/use-blueprint-name-exists", () => ({
  useBlueprintNameExists: (opts: { draft: string | null }) => {
    checkBlueprintName(opts);
    return nameExistsState;
  },
}));

// --- disconnect hook stub: null once disconnected, else the refusal ---
const disconnect = vi.fn(async (_id: string): Promise<string | null> => null);
vi.mock("@/features/blueprints/hooks/use-disconnect-blueprint", () => ({
  useDisconnectBlueprint: () => ({ disconnect, busy: false }),
}));

// --- the Branch row's picker reads the repository's branches (w3/m679) ---
const readBranches = vi.fn();
vi.mock("@/features/services/hooks/use-repo-branches", () => ({
  useRepoBranches: (repo: string | null) => {
    readBranches(repo);
    return { branches: repo ? ["main", "staging"] : [], loading: false };
  },
}));

// --- syncs hook stub ---
const loadMore = vi.fn();
const blueprintSyncsState: {
  syncs: BlueprintSyncView[];
  loading: boolean;
  loadingMore: boolean;
  error: Error | undefined;
  hasMore: boolean;
} = {
  syncs: [],
  loading: false,
  loadingMore: false,
  error: undefined,
  hasMore: false,
};
vi.mock("@/features/blueprints/hooks/use-blueprint-syncs", () => ({
  useBlueprintSyncHead: () => blueprintSyncsState,
  useBlueprintSyncs: () => ({ ...blueprintSyncsState, loadMore }),
}));

// --- the workspace lists a Blueprint's Resources reads its rows from (w3/m680) ---
const lists: {
  services: ServiceView[];
  databases: DatabaseView[];
  keyValues: KeyValueView[];
  buildSources: BuildSourceView[];
  envGroups: EnvGroupView[];
  projects: Array<{ id: string; name: string }>;
  loading: boolean;
} = {
  services: [],
  databases: [],
  keyValues: [],
  buildSources: [],
  envGroups: [],
  projects: [],
  loading: false,
};
const listRead = <T,>(rows: () => T[]) => ({
  loading: lists.loading,
  error: undefined,
  refetch: vi.fn(async () => rows()),
  startPolling: vi.fn(),
  stopPolling: vi.fn(),
});
vi.mock("@/features/services/hooks/use-services", () => ({
  useServices: () => ({
    services: lists.loading ? [] : lists.services,
    ...listRead(() => lists.services),
  }),
}));
vi.mock("@/features/databases/hooks/use-databases", () => ({
  useDatabases: () => ({
    databases: lists.loading ? [] : lists.databases,
    ...listRead(() => lists.databases),
  }),
}));
vi.mock("@/features/keyvalue/hooks/use-key-values", () => ({
  useKeyValues: () => ({
    keyValues: lists.loading ? [] : lists.keyValues,
    ...listRead(() => lists.keyValues),
  }),
}));
vi.mock("@/features/build-sources/hooks/use-build-sources-list", () => ({
  useBuildSourcesList: () => ({
    buildSources: lists.loading ? [] : lists.buildSources,
    ...listRead(() => lists.buildSources),
  }),
}));
vi.mock("@/features/env-groups/hooks/use-env-groups", () => ({
  useEnvGroups: () => ({
    groups: lists.loading ? [] : lists.envGroups,
    ...listRead(() => lists.envGroups),
  }),
}));
vi.mock("@/features/env-groups/hooks/use-env-group-scope-index", () => ({
  useEnvGroupScopeIndex: () => ({
    byId: new Map([["evm-prod", { name: "production", projectId: "prj-1" }]]),
    projects: [{ id: "prj-1", name: "shop" }],
    environments: [],
  }),
}));
// Where the Blueprint's resources are, which decides whether its source rows
// are an Admin's (tested with the Settings card).
vi.mock("@/features/environments/hooks/use-workspace-placement", () => ({
  useWorkspacePlacement: () => ({
    placement: null,
    error: undefined,
    refetch: vi.fn(),
  }),
}));
vi.mock("@/features/projects/hooks/use-projects", async (orig) => ({
  ...(await orig<typeof import("@/features/projects/hooks/use-projects")>()),
  useProjects: () => ({
    projects: lists.projects,
    loading: false,
    error: undefined,
    refetch: vi.fn(),
  }),
}));
vi.mock("@/features/services/hooks/use-service-lifecycle", async (orig) => ({
  ...(await orig<
    typeof import("@/features/services/hooks/use-service-lifecycle")
  >()),
  useServiceLifecycle: () => ({ pending: null, run: vi.fn() }),
}));
vi.mock("@/features/projects/hooks/use-bulk-move", () => ({
  useBulkMove: () => ({
    busy: false,
    closePanel: vi.fn(),
    moveToEnvironment: vi.fn(),
    ungroup: vi.fn(),
    openCreateProject: vi.fn(),
    openCreateEnvironment: vi.fn(),
    modals: null,
  }),
}));
const refetchQueries = vi.fn();
vi.mock("@apollo/client/react", async (orig) => ({
  ...(await orig<typeof import("@apollo/client/react")>()),
  useApolloClient: () => ({ refetchQueries }),
}));
// Each row's menu is the Overview's own (tested with it); here it says
// whether its list lets it offer Move.
function RowMenu({ name }: { name: string }) {
  return (
    <button>
      {name} menu {useMoveDisabled() ? "without Move" : "with Move"}
    </button>
  );
}
vi.mock("@/features/services/components/service-row-actions", () => ({
  ServiceRowActions: ({ service }: { service: ServiceView }) => (
    <RowMenu name={service.name} />
  ),
}));
vi.mock("@/features/databases/components/database-row-actions", () => ({
  DatabaseRowActions: ({ database }: { database: DatabaseView }) => (
    <RowMenu name={database.name} />
  ),
}));
vi.mock("@/features/keyvalue/components/key-value-row-actions", () => ({
  KeyValueRowActions: ({ keyValue }: { keyValue: KeyValueView }) => (
    <RowMenu name={keyValue.name} />
  ),
}));

function bp(overrides: Partial<BlueprintView> = {}): BlueprintView {
  return {
    id: "exs-abc123",
    name: "hello-go",
    resourceSuffix: "",
    repo: "https://github.com/example/hello-go",
    branch: "main",
    path: "bex.yml",
    autoSync: true,
    manifest: "services:\n  - name: api\n    type: web_service",
    status: "active",
    lastSync: null,
    resources: null,
    createdAt: "2026-07-01T00:00:00Z",
    updatedAt: "2026-07-13T00:00:00Z",
    ...overrides,
  };
}

/** One sync as Syncs lists it. */
function run(overrides: Partial<BlueprintSyncView> = {}): BlueprintSyncView {
  return {
    id: "exe-1",
    commitId: "deadbeefcafe",
    commitMessage: "Serve the api from nginx",
    state: "success",
    startedAt: "2026-08-20T00:00:00Z",
    completedAt: "2026-08-20T00:01:00Z",
    errorMessage: null,
    note: null,
    ...overrides,
  };
}

/** One sync as its page reads it. */
function detail(
  overrides: Partial<BlueprintSyncDetailView> = {},
): BlueprintSyncDetailView {
  return {
    ...run({
      id: "exe-planned",
      commitId: "0123456789abcdef",
      state: "created",
    }),
    actionsRecorded: true,
    actions: [
      {
        action: {
          operation: "create",
          kind: "service",
          serviceType: "web_service",
          name: "express-hello-world",
          sourcePath: "#/services/0",
          resourceId: null,
          changedFields: [],
          message: null,
        },
        state: "created",
      },
    ],
    errors: [],
    requiredManualEnvVars: [],
    ...overrides,
  };
}

function renderBlueprintsPage() {
  const rootRoute = createRootRoute();
  const route = createRoute({
    getParentRoute: () => rootRoute,
    path: "/blueprints",
    component: BlueprintsPage,
  });
  const newRoute = createRoute({
    getParentRoute: () => rootRoute,
    path: "/blueprint/new",
    component: () => <div>new blueprint page</div>,
  });
  const router = createRouter({
    routeTree: rootRoute.addChildren([route, newRoute]),
    history: createMemoryHistory({ initialEntries: ["/blueprints"] }),
    context: { client: {} as never, session: null },
  });
  render(<RouterProvider router={router} />);
  return router;
}

const DETAIL_PAGES = {
  "/": IndexRoute,
  "/resources": ResourcesRoute,
  "/syncs": SyncsRoute,
  "/sync/$syncId": SyncRoute,
  "/sync/": HandedOverSyncRoute,
  "/settings": SettingsRoute,
};

/**
 * A Blueprint's layout route with its Resources, Syncs and Settings pages
 * under it, from their file Routes' own options (w3/m677), at `href`. The
 * layout's loader and auth guard stay out; the data hooks are stubbed.
 */
function renderDetailPage(
  href = "/blueprints/exs-abc123",
  { pending = false }: { pending?: boolean } = {},
) {
  const rootRoute = createRootRoute();
  const homeRoute = createRoute({
    getParentRoute: () => rootRoute,
    path: "/",
    component: () => <div>services home</div>,
  });
  const listRoute = createRoute({
    getParentRoute: () => rootRoute,
    path: "/blueprints",
    component: () => <div>blueprints list</div>,
  });
  const layout = createRoute({
    getParentRoute: () => rootRoute,
    path: "/blueprints/$blueprintId",
    // The pending frame is the layout's own pendingComponent, as the router
    // paints it while the title loader runs.
    component: (pending
      ? LayoutRoute.options.pendingComponent
      : LayoutRoute.options.component) as RouteComponent,
  });
  const pages = Object.entries(DETAIL_PAGES).map(([path, page]) =>
    createRoute({
      getParentRoute: () => layout,
      path,
      component: page.options.component as RouteComponent,
    }),
  );
  const router = createRouter({
    // The file Routes' options are typed for the generated tree, not this one.
    routeTree: rootRoute.addChildren([
      homeRoute,
      listRoute,
      layout.addChildren(pages as never) as never,
    ]),
    history: createMemoryHistory({
      initialEntries: [href.startsWith("/") ? href : `/blueprints/${href}`],
    }),
    context: { client: {} as never, session: null },
  });
  render(<RouterProvider router={router} />);
  return router;
}

/** The header's one action, Render's Manual sync (w3/m677). */
const manualSync = () => screen.findByRole("button", { name: "Manual sync" });

beforeEach(() => {
  blueprintsState.blueprints = [];
  blueprintsState.loading = false;
  blueprintsState.error = undefined;
  blueprintDetailState.blueprint = null;
  blueprintDetailState.loading = false;
  blueprintDetailState.error = undefined;
  blueprintDetailState.refetch = vi.fn();
  blueprintSyncsState.syncs = [];
  blueprintSyncsState.loading = false;
  blueprintSyncsState.loadingMore = false;
  blueprintSyncsState.error = undefined;
  blueprintSyncsState.hasMore = false;
  loadMore.mockClear();
  blueprintSyncState.sync = null;
  blueprintSyncState.loading = false;
  blueprintSyncState.error = undefined;
  blueprintSyncState.approving = false;
  blueprintSyncState.approveError = null;
  approve.mockClear();
  readSync.mockClear();
  readBranches.mockClear();
  disconnect.mockReset();
  disconnect.mockResolvedValue(null);
  update.mockReset();
  update.mockResolvedValue({ ok: true });
  nameExistsState.taken = false;
  nameExistsState.checking = false;
  checkBlueprintName.mockClear();
  vi.mocked(useCapabilities).mockReturnValue(mockCapabilities());
  plan.mockReset();
  plan.mockResolvedValue({ status: "planned", syncId: "exe-planned" });
  lists.services = [];
  lists.databases = [];
  lists.keyValues = [];
  lists.buildSources = [];
  lists.envGroups = [];
  lists.projects = [];
  lists.loading = false;
  refetchQueries.mockClear();
});

describe("BlueprintsPage (list)", () => {
  it("renders blueprint rows with name/repo/branch/status", async () => {
    blueprintsState.blueprints = [
      bp({
        name: "hello-go",
        repo: "https://github.com/example/hello-go",
        branch: "main",
      }),
    ];

    renderBlueprintsPage();

    expect(await screen.findByText("hello-go")).toBeInTheDocument();
    expect(
      screen.getByText("https://github.com/example/hello-go"),
    ).toBeInTheDocument();
    expect(screen.getByText("main")).toBeInTheDocument();
    expect(screen.getByText("Active")).toBeInTheDocument();
  });

  // w8/m153: several Blueprints can be made from one file, so name, repo and
  // branch can all be equal; the suffix each adds to its resource names is
  // what tells them apart.
  it("tells apart Blueprints made from one file by their resource suffix", async () => {
    blueprintsState.blueprints = [
      bp({ id: "exs-first" }),
      bp({ id: "exs-second", resourceSuffix: "ab12" }),
    ];

    renderBlueprintsPage();

    const [first, second] = (await screen.findAllByRole("row")).slice(1);
    const suffix = within(second).getByText("-ab12");
    expect(suffix).toHaveAttribute("title", "Resource name suffix");
    expect(suffix).toHaveTextContent("Resource name suffix -ab12");
    // The name stays the link, and a Blueprint without a suffix shows none.
    expect(within(second).getByRole("link")).toHaveTextContent(/^hello-go$/);
    expect(within(first).getAllByRole("cell")[0]).toHaveTextContent(
      /^hello-go$/,
    );
    expect(
      within(first).queryByTitle("Resource name suffix"),
    ).not.toBeInTheDocument();
  });

  it("shows empty state with auto-registration copy when there are no blueprints", async () => {
    renderBlueprintsPage();

    // Render's wording (w3/049): "Blueprint instance", not "blueprint".
    expect(
      await screen.findByText(
        "You haven't created any Blueprint instances yet.",
      ),
    ).toBeInTheDocument();
    expect(screen.getByText(/auto-register/i)).toBeInTheDocument();
  });

  it("offers New Blueprint from the empty state itself (ADR075 D1)", async () => {
    const router = renderBlueprintsPage();
    const buttons = await screen.findAllByRole("button", {
      name: "New Blueprint Instance",
    });
    expect(buttons).toHaveLength(2); // header + empty state
    await userEvent.click(buttons[1]);
    expect(router.state.location.pathname).toBe("/blueprint/new");
  });

  // w3/m681: Render's list (`IACSourcesForUser-*.js`) offers only New
  // Blueprint Instance; Generate Blueprint starts from selected resources.
  it("offers New Blueprint Instance only in its header, as Render's list does", async () => {
    blueprintsState.blueprints = [bp()];
    renderBlueprintsPage();
    await screen.findByText("hello-go");
    const header = document.querySelector<HTMLElement>("[data-page-header]")!;
    expect(
      within(header)
        .getAllByRole("button")
        .map((button) => button.textContent),
    ).toStrictEqual(["New Blueprint Instance"]);
    expect(screen.queryByText("Generate Blueprint")).toBeNull();
  });

  it("shows an error state when the query fails", async () => {
    blueprintsState.error = new Error("network down");
    renderBlueprintsPage();

    expect(
      await screen.findByText("We couldn't load your Blueprints"),
    ).toBeInTheDocument();
    expect(screen.queryByRole("table")).not.toBeInTheDocument();
  });

  it("navigates to the New Blueprint page (Render-parity create flow)", async () => {
    const router = renderBlueprintsPage();

    // The header's button; an empty list also offers the empty-state one.
    const [headerButton] = await screen.findAllByRole("button", {
      name: "New Blueprint Instance",
    });
    await userEvent.click(headerButton);

    expect(await screen.findByText("new blueprint page")).toBeInTheDocument();
    expect(router.state.location.pathname).toBe("/blueprint/new");
  });
});

const SYNCS = "/blueprints/exs-abc123/syncs";
const SETTINGS = "/blueprints/exs-abc123/settings";

describe("a Blueprint's pages (w3/m677)", () => {
  it.each([
    [
      "/blueprints/exs-abc123",
      "Resources",
      "No resources managed by this Blueprint",
    ],
    [
      "/blueprints/exs-abc123/resources",
      "Resources",
      "No resources managed by this Blueprint",
    ],
    [SYNCS, "Syncs", "No syncs yet."],
    [SETTINGS, "Settings", "render.yaml manifest"],
  ])(
    "%s opens with its heading, %s, and holds its own cards",
    async (href, heading, card) => {
      blueprintDetailState.blueprint = bp();
      renderDetailPage(href);

      expect(
        await screen.findByRole("heading", { level: 2, name: heading }),
      ).toBeInTheDocument();
      expect(screen.getByText(card)).toBeInTheDocument();
      // The stacked page is gone: each page holds only its own cards.
      const others = [
        "No resources managed by this Blueprint",
        "No syncs yet.",
        "render.yaml manifest",
      ].filter((other) => other !== card);
      for (const other of others) {
        expect(screen.queryByText(other)).not.toBeInTheDocument();
      }
    },
  );

  it("names the Blueprint in the header with one action, Manual sync", async () => {
    blueprintDetailState.blueprint = bp({ status: "in_sync" });
    renderDetailPage(SETTINGS);

    const heading = await screen.findByRole("heading", { level: 1 });
    expect(heading).toHaveTextContent(/^hello-go$/);
    const header = heading.parentElement!.parentElement!;
    expect(
      within(header)
        .getAllByRole("button")
        .map((button) => button.textContent),
    ).toEqual(["Manual sync"]);
    expect(within(header).getByText("In Sync")).toBeInTheDocument();
  });

  it("disconnects from Settings, and offers Disconnect nowhere else", async () => {
    blueprintDetailState.blueprint = bp();
    const user = userEvent.setup();
    const router = renderDetailPage(SETTINGS);

    await user.click(
      await screen.findByRole("button", { name: "Disconnect Blueprint" }),
    );
    await user.click(
      within(await screen.findByRole("alertdialog")).getByRole("button", {
        name: "Disconnect Blueprint",
      }),
    );
    expect(disconnect).toHaveBeenCalledWith("exs-abc123");
    expect(await screen.findByText("blueprints list")).toBeInTheDocument();
    expect(router.state.location.pathname).toBe("/blueprints");
  });

  it.each(["/blueprints/exs-abc123", SYNCS])(
    "offers no Disconnect on %s",
    async (href) => {
      blueprintDetailState.blueprint = bp();
      renderDetailPage(href);

      await manualSync();
      expect(
        screen.queryByRole("button", { name: "Disconnect Blueprint" }),
      ).not.toBeInTheDocument();
    },
  );

  // Render disables Manual sync and Disconnect Blueprint behind its
  // no-permission tooltip without updateBlueprint; bex-api changes a
  // Blueprint under can_create.
  it("holds Manual sync and Disconnect for a role that cannot change the Blueprint", async () => {
    vi.mocked(useCapabilities).mockReturnValue(viewerCapabilities());
    blueprintDetailState.blueprint = bp();
    const user = userEvent.setup();
    renderDetailPage(SETTINGS);

    const button = await manualSync();
    expect(button).toBeDisabled();
    expect(
      screen.getByRole("button", { name: "Disconnect Blueprint" }),
    ).toBeDisabled();
    await user.hover(button.parentElement!);
    expect((await screen.findAllByText(CREATE_REASON)).length).toBeGreaterThan(
      0,
    );
  });
});

// w3/m680: Resources draws Render's tables (docs/render-artifacts/
// blueprint-pages.md): the Overview's resource table for services, Postgres
// and Key Value, with the selection toolbar and row menus offering no Move;
// Build Sources; Environment Groups; each only with rows.
describe("a Blueprint's Resources (w3/m680)", () => {
  const fsn1 = { id: "fsn1", name: "Falkenstein, Germany" };
  const api = {
    id: "srv-api",
    name: "api",
    type: "web_service",
    runtime: "go",
    region: "oregon",
    dataCenter: fsn1,
    phase: "Running",
    suspended: false,
    createdAt: "2026-11-01T00:00:00Z",
    updatedAt: "2026-11-02T00:00:00Z",
  } as ServiceView;
  const db = {
    id: "dpg-orders",
    name: "orders",
    status: "available",
    version: "16",
    dataCenter: fsn1,
    createdAt: "2026-11-01T00:00:00Z",
    updatedAt: "2026-11-02T00:00:00Z",
    suspended: "not_suspended",
  } as DatabaseView;
  const cache = {
    id: "red-cache",
    name: "cache",
    status: "available",
    version: "8",
    dataCenter: fsn1,
    createdAt: "2026-11-01T00:00:00Z",
    updatedAt: "2026-11-02T00:00:00Z",
    suspended: false,
  } as KeyValueView;
  const image = (
    id: string,
    name: string,
    projectId: string | null,
    serviceLinks: string[],
    latestBuild: {
      id: string;
      status: string;
      createdAt: string;
      updatedAt: string;
    } | null = null,
  ) =>
    ({
      id,
      name,
      projectId,
      kind: "image",
      git: null,
      image: { imageUrl: `docker.io/acme/${name}:latest` },
      serviceLinks: serviceLinks.map((link) => ({ id: link, name: link })),
      latestBuild,
      updatedAt: "2026-11-02T00:00:00Z",
    }) as unknown as BuildSourceView;
  const shared = {
    id: "evg-shared",
    name: "shared",
    environmentId: "evm-prod",
    serviceLinks: ["srv-api"],
    envVarKeys: ["A", "B"],
    secretFileNames: [],
    updatedAt: "2026-11-02T00:00:00Z",
  } as unknown as EnvGroupView;
  const managed = [
    { id: "srv-api", name: "api", type: "web_service" },
    { id: "dpg-orders", name: "orders", type: "postgres" },
    { id: "red-cache", name: "cache", type: "key_value" },
    { id: "bds-web", name: "web-image", type: "build_source" },
    { id: "bds-tools", name: "tools", type: "build_source" },
    { id: "evg-shared", name: "shared", type: "environment_group" },
  ];
  beforeEach(() => {
    lists.services = [
      api,
      { ...api, id: "srv-other", name: "not-managed" } as ServiceView,
    ];
    lists.databases = [db];
    lists.keyValues = [cache];
    lists.buildSources = [
      image("bds-web", "web-image", "prj-1", ["srv-api"], {
        id: "bld-web1",
        status: "succeeded",
        createdAt: "2026-11-28T10:00:00Z",
        updatedAt: "2026-11-28T10:01:00Z",
      }),
      image("bds-tools", "tools", null, []),
    ];
    lists.envGroups = [shared];
    lists.projects = [{ id: "prj-1", name: "shop" }];
  });

  /** Each table's column labels and its rows' text, in page order. */
  async function tables() {
    await screen.findByRole("heading", { level: 2, name: "Resources" });
    return screen.getAllByRole("table").map((table) => ({
      columns: within(table)
        .queryAllByRole("columnheader")
        .map((th) => th.textContent),
      rows: within(table)
        .getAllByRole("row")
        .slice(1)
        .map((row) => row.textContent),
    }));
  }

  it("draws its services and datastores in the Overview's table, with each row's menu offering no Move", async () => {
    blueprintDetailState.blueprint = bp({ resources: managed.slice(0, 3) });
    renderDetailPage();

    const [resources, ...others] = await tables();
    expect(others).toEqual([]);
    expect(resources.columns).toEqual([
      "",
      "Type",
      "Service Name",
      "Status",
      "Runtime",
      "Data center",
      "Updated",
      "Actions",
    ]);
    // The file's resources only, in its order, each linked to its page, each
    // in the data center the API answers, whatever region the file names
    // (w10/m1021).
    expect(resources.rows).toHaveLength(3);
    for (const row of resources.rows) {
      expect(row).toContain("Falkenstein, Germany");
    }
    expect(screen.getByRole("link", { name: "api" })).toHaveAttribute(
      "href",
      "/services/srv-api",
    );
    expect(screen.getByRole("link", { name: "orders" })).toHaveAttribute(
      "href",
      "/databases/dpg-orders",
    );
    expect(screen.getByRole("link", { name: "cache" })).toHaveAttribute(
      "href",
      "/keyvalue/red-cache",
    );
    expect(screen.queryByText("not-managed")).not.toBeInTheDocument();
    expect(screen.getByText("PostgreSQL 16")).toBeInTheDocument();
    for (const name of ["api", "orders", "cache"]) {
      expect(
        screen.getByRole("button", { name: `${name} menu without Move` }),
      ).toBeInTheDocument();
    }
  });

  it("offers Suspend for a selected service, and no Move", async () => {
    blueprintDetailState.blueprint = bp({ resources: managed.slice(0, 3) });
    const user = userEvent.setup();
    renderDetailPage();

    await user.click(
      await screen.findByRole("checkbox", { name: "Select api" }),
    );
    expect(screen.getByText("Selected: 1")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Suspend" })).toBeEnabled();
    expect(screen.queryByRole("combobox")).not.toBeInTheDocument();
    expect(
      screen.queryByRole("button", { name: "Move" }),
    ).not.toBeInTheDocument();
  });

  it("draws its build sources under Build Source Name and Latest build, a row per project, the unused one Unlinked", async () => {
    blueprintDetailState.blueprint = bp({ resources: managed.slice(3, 5) });
    renderDetailPage();

    expect(await tables()).toEqual([
      {
        columns: ["Build Source Name", "Latest build", "Source", "Updated"],
        rows: [
          "Ungrouped",
          expect.stringMatching(/^toolsUnlinked—docker\.io\/acme\/tools/),
          "shop",
          expect.stringMatching(
            /^web-imageSucceededbld-web1docker\.io\/acme\/web-image/,
          ),
        ],
      },
    ]);
    expect(screen.getByRole("link", { name: "web-image" })).toHaveAttribute(
      "href",
      "/build-sources/bds-web",
    );
    expect(screen.getByRole("link", { name: /bld-web1/ })).toHaveAttribute(
      "href",
      "/build-sources/bds-web/builds/bld-web1",
    );
  });

  it("draws its environment groups in the Env Groups table (omitting unused Secret Files)", async () => {
    blueprintDetailState.blueprint = bp({ resources: managed.slice(5) });
    renderDetailPage();

    const [groups, ...others] = await tables();
    expect(others).toEqual([]);
    expect(groups.columns).toEqual([
      "Env Group Name",
      "Environment",
      "Env Vars",
      "Updated",
    ]);
    expect(groups.rows).toEqual([
      expect.stringMatching(
        /^sharedevg-shared · 1 linked serviceshop \/ production2November 2, 2026/,
      ),
    ]);
    expect(screen.getByRole("link", { name: "shared" })).toHaveAttribute(
      "href",
      "/env-groups/evg-shared",
    );
  });

  it("draws its three tables in Render's order", async () => {
    blueprintDetailState.blueprint = bp({ resources: managed });
    renderDetailPage();

    expect((await tables()).map((table) => table.columns[1] ?? "")).toEqual([
      "Type",
      "Latest build",
      "Environment",
    ]);
  });

  it.each([
    ["new", bp({ resources: null })],
    ["awaiting approval", bp({ status: "created", resources: [] })],
    [
      "whose last sync failed",
      bp({ status: "error", lastSync: "2026-08-26T10:26:53Z", resources: [] }),
    ],
  ])(
    "reads Render's sentence for a Blueprint %s managing nothing",
    async (_label, blueprint) => {
      blueprintDetailState.blueprint = blueprint;
      renderDetailPage();

      expect(
        await screen.findByText("No resources managed by this Blueprint"),
      ).toBeInTheDocument();
      expect(screen.queryByRole("table")).not.toBeInTheDocument();
      expect(screen.queryByRole("link", { name: "Go to Syncs" })).toBeNull();
    },
  );

  const fileErrors = [
    {
      code: "",
      error: 'unknown plan "huge"',
      line: 4,
      column: 11,
      path: "services[0].plan",
    },
    {
      code: "",
      error: "a name is required",
      line: 9,
      column: 5,
      path: "databases[0]",
    },
  ];

  it.each([
    [fileErrors, "There were a few problems syncing with your Blueprint file:"],
    [
      fileErrors.slice(0, 1),
      "There was a problem syncing with your Blueprint file:",
    ],
  ])(
    "lists the file's located errors in place of the tables when the newest sync failed on it",
    async (errors, sentence) => {
      blueprintDetailState.blueprint = bp({ resources: managed });
      blueprintSyncsState.syncs = [
        run({ id: "exe-failed", state: "error" }),
        run(),
      ];
      blueprintSyncState.sync = detail({
        id: "exe-failed",
        state: "error",
        actions: [],
        errors,
      });
      renderDetailPage();

      const problems = await screen.findByTestId("blueprint-file-problems");
      expect(readSync).toHaveBeenCalledWith("exs-abc123", "exe-failed");
      expect(within(problems).getByText(sentence)).toBeInTheDocument();
      expect(
        within(problems).getByText("line 4, column 11 · services[0].plan"),
      ).toBeInTheDocument();
      expect(
        within(problems).getByText('unknown plan "huge"', { exact: false }),
      ).toBeInTheDocument();
      expect(screen.queryByRole("table")).not.toBeInTheDocument();
    },
  );

  it.each(["repo_not_found_or_no_access", "access_denied"] as const)(
    "shows Render's inaccessible-repo notice with GitHub connect in place of tables when newest sync failed with %s (w3/143)",
    async (failureReason) => {
      connectGit.mockClear();
      blueprintDetailState.blueprint = bp({
        repo: "https://github.com/acme/private-app",
        resources: managed,
      });
      blueprintSyncsState.syncs = [
        run({ id: "exe-unreach", state: "error", failureReason }),
        run(),
      ];
      renderDetailPage();

      const notice = await screen.findByTestId("blueprint-repo-inaccessible");
      expect(
        within(notice).getByText("bex cannot access the following repo:"),
      ).toBeInTheDocument();
      const repoLink = within(notice).getByRole("link", {
        name: "https://github.com/acme/private-app",
      });
      expect(repoLink).toHaveAttribute(
        "href",
        "https://github.com/acme/private-app",
      );
      expect(repoLink).toHaveAttribute("target", "_blank");
      expect(
        within(notice).getByText(
          "Please make sure the repository exists, or if this is a private repository, connect your Git provider to bex.",
        ),
      ).toBeInTheDocument();
      const connectBtn = within(notice).getByRole("button", {
        name: "Connect GitHub account",
      });
      await userEvent.setup().click(connectBtn);
      expect(connectGit).toHaveBeenCalledTimes(1);
      expect(screen.queryByRole("table")).not.toBeInTheDocument();
      expect(readSync).not.toHaveBeenCalled();
    },
  );

  it.each(["file_not_found", "rate_limited"] as const)(
    "keeps its tables when the newest sync failed with %s instead of an inaccessible repo",
    async (failureReason) => {
      blueprintDetailState.blueprint = bp({ resources: managed.slice(0, 1) });
      blueprintSyncsState.syncs = [
        run({ id: "exe-failed", state: "error", failureReason }),
      ];
      blueprintSyncState.sync = detail({
        id: "exe-failed",
        state: "error",
        failureReason,
        errors: [
          {
            code: "",
            error: "temporary fetch error",
            line: 0,
            column: 0,
            path: "",
          },
        ],
      });
      renderDetailPage();

      expect(await screen.findByRole("link", { name: "api" })).toBeVisible();
      expect(
        screen.queryByTestId("blueprint-repo-inaccessible"),
      ).not.toBeInTheDocument();
    },
  );

  it("keeps its tables when the newest sync failed after planning", async () => {
    blueprintDetailState.blueprint = bp({ resources: managed.slice(0, 1) });
    blueprintSyncsState.syncs = [run({ id: "exe-failed", state: "error" })];
    blueprintSyncState.sync = detail({
      id: "exe-failed",
      state: "error",
      errors: [
        {
          code: "",
          error: "deploy of api failed",
          line: 0,
          column: 0,
          path: "",
        },
      ],
    });
    renderDetailPage();

    expect(await screen.findByRole("link", { name: "api" })).toBeVisible();
    expect(
      screen.queryByTestId("blueprint-file-problems"),
    ).not.toBeInTheDocument();
  });

  it("keeps its tables once a newer sync succeeded, reading no failed sync", async () => {
    blueprintDetailState.blueprint = bp({ resources: managed.slice(0, 1) });
    blueprintSyncsState.syncs = [
      run(),
      run({ id: "exe-failed", state: "error" }),
    ];
    renderDetailPage();

    expect(await screen.findByRole("link", { name: "api" })).toBeVisible();
    expect(readSync).not.toHaveBeenCalled();
  });

  /** The page's tables as a frame and a ready page share them. */
  function frameShape(page: Element) {
    return {
      toolbars: page.querySelectorAll(".min-h-8").length,
      tables: [...page.querySelectorAll("table")].map((table) => ({
        columns: [...table.querySelectorAll("th")].map((th) => th.textContent),
        columnClasses: [...table.querySelectorAll("th")].map(
          (th) => th.className,
        ),
        rows: table.querySelectorAll("tbody tr").length,
      })),
      gaps: [...page.querySelectorAll(".space-y-8")].length,
    };
  }
  const pageUnderHeading = async () =>
    (
      await screen.findByRole("heading", { level: 2, name: "Resources" })
    ).closest(".max-w-5xl")!;

  // The frame reserves one project's row over the build sources: a Blueprint
  // whose build sources share a project (or none) pends in its exact shape.
  const oneProject = () => [
    image("bds-web", "web-image", "prj-1", ["srv-api"]),
    image("bds-tools", "tools", "prj-1", []),
  ];

  it("pends in the shape of its three tables, from the Blueprint already read", async () => {
    lists.buildSources = oneProject();
    lists.envGroups = [{ ...shared, secretFileNames: ["tls.crt"] }];
    blueprintDetailState.blueprint = bp({ resources: managed });
    renderDetailPage();
    await screen.findByRole("link", { name: "shared" });
    const ready = frameShape(await pageUnderHeading());
    cleanup();

    // The layout is still adopting the Blueprint's workspace or running its
    // title loader: the Blueprint is read, its page not yet drawn.
    renderDetailPage("/blueprints/exs-abc123", { pending: true });
    const page = await pageUnderHeading();
    expect(
      page.querySelector('[data-route-skeleton="blueprint-resources"]'),
    ).not.toBeNull();
    expect(frameShape(page)).toEqual(ready);
  });

  it("frames its tables while the workspace's lists load", async () => {
    lists.buildSources = oneProject();
    lists.envGroups = [{ ...shared, secretFileNames: ["tls.crt"] }];
    blueprintDetailState.blueprint = bp({ resources: managed });
    renderDetailPage();
    await screen.findByRole("link", { name: "shared" });
    const ready = frameShape(await pageUnderHeading());
    cleanup();

    lists.loading = true;
    renderDetailPage();
    const page = await pageUnderHeading();
    expect(page.querySelector('[data-skeleton-region="resources"]')).toBeNull();
    expect(screen.queryByRole("link", { name: "api" })).not.toBeInTheDocument();
    expect(frameShape(page)).toEqual(ready);
  });

  it("pends as Render's empty card for a Blueprint that manages nothing", async () => {
    blueprintDetailState.blueprint = bp({ resources: [] });
    renderDetailPage("/blueprints/exs-abc123", { pending: true });
    const page = await pageUnderHeading();
    expect(page.querySelectorAll("[data-slot=card]")).toHaveLength(1);
    expect(page.querySelector("table")).toBeNull();
  });
});

// w3/m677 t006: each page's pending frame is a structural preview of its
// ready page: the same header boxes, the same cards in the same order with
// the same titles, table columns and field labels, and the same labelled
// controls at the same sizes. jsdom has no layout; the pixel comparison at
// 1440 and 390 is the browser walk's (the milestone README).
describe("each Blueprint page's pending frame (w3/m677)", () => {
  const NAME = "hello-go";
  const boxClasses = (element: Element) =>
    element.className
      .split(" ")
      .filter((name) => name && name !== "invisible")
      .join(" ");
  // The page under its heading: its cards (with their edit-in-place rows'
  // labels, w3/m679), its sync cards (w3/m678), then its loose controls.
  const pageShape = (heading: Element) => {
    const page = heading.closest(".max-w-5xl")!;
    return {
      cards: [...page.querySelectorAll("[data-slot=card]")].map((card) => ({
        title: (
          card.querySelector("[data-slot=card-title]")?.textContent ?? ""
        ).replace(NAME, ""),
        columns: [...card.querySelectorAll("th")].map((th) => th.textContent),
        labels: [...card.querySelectorAll("dt")].map((dt) => dt.textContent),
        rows: [
          ...card.querySelectorAll(
            "[data-slot=card-content] > .space-y-2 > div:first-child > div:first-child",
          ),
        ].map((label) => label.textContent),
      })),
      syncCards: [...page.querySelectorAll(".rounded-lg.border.bg-card")].map(
        (card) => ({
          box: boxClasses(card),
          lines: [...card.querySelectorAll(".h-5, .leading-5")].length,
        }),
      ),
      controls: [...page.querySelectorAll("[data-slot=button], .invisible")]
        .filter((control) => control.textContent)
        .map((control) => ({
          label: control.textContent,
          classes: boxClasses(control),
        })),
    };
  };

  // The page's heading: the layout's, or on Settings the Settings card's
  // title (w3/m679).
  const pageHeading = () =>
    screen.findByText(
      (_, element) =>
        element?.tagName === "H2" &&
        ["Resources", "Syncs", "Settings"].includes(element.textContent ?? ""),
    );

  async function ready(href: string) {
    renderDetailPage(href);
    const heading = await pageHeading();
    await screen.findByRole("heading", { level: 1 });
    const header = screen
      .getByRole("heading", { level: 1 })
      .closest(".border-b")!;
    const shape = {
      heading: heading.textContent,
      header: datastoreHeaderGeometry(header),
      page: pageShape(heading),
    };
    cleanup();
    return shape;
  }

  async function pending(href: string) {
    renderDetailPage(href, { pending: true });
    const heading = await pageHeading();
    const header = document.querySelector(
      '[data-skeleton-region="resource-header"]',
    )!;
    expect(header).not.toBeNull();
    return {
      heading: heading.textContent,
      header: datastoreHeaderGeometry(header),
      page: pageShape(heading),
    };
  }

  // Resources' frame draws the Blueprint's tables (w3/m680, below).
  it.each([SYNCS, SETTINGS])("%s pends in its ready shape", async (href) => {
    blueprintDetailState.blueprint = bp();
    // Syncs' frame holds three sync cards.
    blueprintSyncsState.syncs = ["exe-3", "exe-2", "exe-1"].map((id) =>
      run({ id }),
    );
    const readyShape = await ready(href);
    blueprintDetailState.blueprint = null;
    blueprintDetailState.loading = true;

    expect(await pending(href)).toEqual(readyShape);
  });

  // w3/m680: a wrapping header put Manual sync on a second line only under a
  // long name, which the frame cannot know, so most ready headers on a phone
  // stood 40px taller than the frame. Its rows are fixed per breakpoint.
  it.each(["api", "a-blueprint-name-long-enough-to-truncate-on-any-phone"])(
    "lays the header out without regard to the name %s",
    async (name) => {
      blueprintDetailState.blueprint = bp({ name });
      const readyShape = await ready(SYNCS);
      blueprintDetailState.blueprint = null;
      blueprintDetailState.loading = true;
      const pendingShape = await pending(SYNCS);

      expect(pendingShape.header).toEqual(readyShape.header);
      const row = readyShape.header.row.split(" ");
      expect(row).toEqual(
        expect.arrayContaining(["flex-col", "sm:flex-row", "sm:items-center"]),
      );
      expect(row).not.toContain("flex-wrap");
    },
  );

  // A sync's page heads itself (w3/m678): its frame holds the heading's line,
  // the sync's card without View details and the card of its actions.
  it("frames a sync's page in its ready shape", async () => {
    blueprintDetailState.blueprint = bp();
    blueprintSyncState.sync = detail();
    renderDetailPage("/blueprints/exs-abc123/sync/exe-planned");
    const heading = await screen.findByRole("heading", {
      level: 2,
      name: "Sync: 0123456",
    });
    const readyPage = heading.parentElement!;
    const readyCard = readyPage.querySelector(".rounded-lg.border.bg-card")!;
    const readyShape = {
      lineBox: heading.className.includes("leading-7"),
      card: boxClasses(readyCard),
      // The text column's lines, and the columns beside the icon.
      cardLines: readyCard.querySelector(":scope > div > div")!.children.length,
      cardColumns: readyCard.querySelectorAll(":scope > div > div").length,
      sections: readyPage.querySelectorAll("[data-slot=card]").length,
    };
    cleanup();

    const { container } = render(<BlueprintSyncPageSkeleton />);
    const frame = container.querySelector(
      '[data-route-skeleton="blueprint-sync"]',
    )!;
    const pendingCard = frame.querySelector(".rounded-lg.border.bg-card")!;
    expect({
      lineBox: !!frame.querySelector(
        '[data-skeleton-region="sync-heading"] .h-7',
      ),
      card: boxClasses(pendingCard),
      cardLines:
        pendingCard.querySelector(":scope > div > div")!.children.length,
      cardColumns: pendingCard.querySelectorAll(":scope > div > div").length,
      sections: frame.querySelectorAll("[data-slot=card]").length,
    }).toEqual(readyShape);
  });
});

describe("Syncs (w3/m678)", () => {
  it("lists Render's sync cards: state, linked commit and message, View details, the time", async () => {
    blueprintDetailState.blueprint = bp();
    blueprintSyncsState.syncs = [
      run({ id: "exe-3", state: "running", commitId: "aaaaaaa1111" }),
      run({ id: "exe-2", state: "error", commitId: "bbbbbbb2222" }),
      run({ id: "exe-1", commitId: "ccccccc3333", commitMessage: "" }),
    ];
    renderDetailPage(SYNCS);

    const cards = await screen.findAllByTestId("blueprint-sync-card");
    expect(cards).toHaveLength(3);
    const [running, failed, succeeded] = cards;
    expect(within(running).getByRole("img", { name: "Running" })).toBeVisible();
    // Only a sync that is applying carries a badge.
    expect(within(running).getByText("Running")).toBeVisible();
    expect(within(failed).getByRole("img", { name: "Error" })).toBeVisible();
    expect(within(failed).queryByText("Error")).not.toBeInTheDocument();
    expect(
      within(succeeded).getByRole("img", { name: "Success" }),
    ).toBeVisible();

    const commit = within(running).getByRole("link", { name: "aaaaaaa" });
    expect(commit).toHaveAttribute(
      "href",
      "https://github.com/example/hello-go/commit/aaaaaaa1111",
    );
    expect(commit).toHaveAttribute("target", "_blank");
    expect(within(running).getByText("Serve the api from nginx")).toBeVisible();
    // No message: the short id alone, no dangling colon.
    expect(within(succeeded).queryByText(":")).not.toBeInTheDocument();
    expect(
      within(failed).getByRole("link", { name: "View details" }),
    ).toHaveAttribute("href", "/blueprints/exs-abc123/sync/exe-2");
    expect(within(failed).getByRole("time")).toHaveAttribute(
      "dateTime",
      "2026-08-20T00:00:00Z",
    );
  });

  it("reads older syncs with Load more while there are more", async () => {
    blueprintDetailState.blueprint = bp();
    blueprintSyncsState.syncs = [run()];
    blueprintSyncsState.hasMore = true;
    const user = userEvent.setup();
    renderDetailPage(SYNCS);

    await user.click(await screen.findByRole("button", { name: "Load more" }));
    expect(loadMore).toHaveBeenCalledOnce();
  });

  it("offers no Load more on the last page", async () => {
    blueprintDetailState.blueprint = bp();
    blueprintSyncsState.syncs = [run()];
    renderDetailPage(SYNCS);

    await screen.findByTestId("blueprint-sync-card");
    expect(
      screen.queryByRole("button", { name: "Load more" }),
    ).not.toBeInTheDocument();
  });

  // w6/043: the syncs read is not awaited by the route's title loader, so a
  // fresh visit has an in-flight window: it never reads "No syncs yet.".
  it("shows the cards' shape, not the empty copy, while syncs load", async () => {
    blueprintDetailState.blueprint = bp();
    blueprintSyncsState.loading = true;
    renderDetailPage(SYNCS);

    await screen.findAllByText("hello-go");
    expect(screen.queryByText("No syncs yet.")).not.toBeInTheDocument();
    expect(
      document.querySelectorAll(
        '[data-skeleton-region="sync-history-rows"] .rounded-lg.border.bg-card',
      ),
    ).toHaveLength(3);
  });

  it("keeps the cards during a refetch", async () => {
    blueprintDetailState.blueprint = bp();
    blueprintSyncsState.loading = true;
    blueprintSyncsState.syncs = [run()];
    renderDetailPage(SYNCS);

    expect(await screen.findByTestId("blueprint-sync-card")).toBeVisible();
    expect(
      document.querySelector('[data-skeleton-region="sync-history-rows"]'),
    ).not.toBeInTheDocument();
  });
});

describe("a sync's page (w3/m678)", () => {
  const PAGE = "/blueprints/exs-abc123/sync/exe-planned";

  it("reviews a waiting plan and approves it with the values it needs", async () => {
    blueprintDetailState.blueprint = bp({ status: "created" });
    blueprintSyncState.sync = detail({
      requiredManualEnvVars: [
        {
          serviceType: "web",
          serviceName: "express-hello-world",
          key: "API_TOKEN",
        },
      ],
    });
    const user = userEvent.setup();
    renderDetailPage(PAGE);

    expect(
      await screen.findByRole("heading", { level: 2, name: "Sync: 0123456" }),
    ).toBeVisible();
    // The layout's own page heading gives way to the sync's.
    expect(
      screen.queryByRole("heading", { level: 2, name: "Syncs" }),
    ).not.toBeInTheDocument();
    expect(readSync).toHaveBeenCalledWith("exs-abc123", "exe-planned");
    const card = screen.getByTestId("blueprint-sync-card");
    expect(within(card).queryByText("View details")).not.toBeInTheDocument();
    const actions = screen.getByRole("list", { name: "Planned changes" });
    expect(actions).toHaveTextContent("Create web service express-hello-world");
    expect(
      within(actions).getByRole("img", { name: "Awaiting approval" }),
    ).toBeVisible();

    await user.type(
      screen.getByLabelText("express-hello-world: API_TOKEN"),
      "s3cret",
    );
    await user.click(screen.getByRole("button", { name: "Approve" }));
    expect(approve).toHaveBeenCalledWith({
      [manualEnvVarKey({
        serviceType: "web",
        serviceName: "express-hello-world",
        key: "API_TOKEN",
      })]: "s3cret",
    });
  });

  it("says why Approve failed, under the button", async () => {
    blueprintDetailState.blueprint = bp({ status: "created" });
    blueprintSyncState.sync = detail();
    blueprintSyncState.approveError = "Couldn't approve this sync. Try again.";
    renderDetailPage(PAGE);

    expect(await screen.findByRole("alert")).toHaveTextContent(
      "Couldn't approve this sync. Try again.",
    );
    expect(screen.getByRole("button", { name: "Approve" })).toBeEnabled();
  });

  it("holds Approve for a role that cannot change the Blueprint", async () => {
    vi.mocked(useCapabilities).mockReturnValue(viewerCapabilities());
    blueprintDetailState.blueprint = bp({ status: "created" });
    blueprintSyncState.sync = detail();
    renderDetailPage(PAGE);

    expect(
      await screen.findByRole("button", { name: "Approve" }),
    ).toBeDisabled();
  });

  it.each([
    ["running", "Running"],
    ["success", "Success"],
  ])("follows a %s sync's actions, with no Approve", async (state, label) => {
    blueprintDetailState.blueprint = bp();
    const base = detail();
    blueprintSyncState.sync = detail({
      state,
      actions: base.actions.map((a) => ({ ...a, state })),
    });
    renderDetailPage(PAGE);

    const actions = await screen.findByRole("list", {
      name: "Planned changes",
    });
    expect(within(actions).getByRole("img", { name: label })).toBeVisible();
    expect(
      screen.queryByRole("button", { name: "Approve" }),
    ).not.toBeInTheDocument();
  });

  it("shows each action's own icon and failure reason on a failed sync", async () => {
    blueprintDetailState.blueprint = bp();
    const baseAction = detail().actions[0].action;
    blueprintSyncState.sync = detail({
      state: "error",
      errorMessage: "service quota reached",
      actions: [
        {
          action: { ...baseAction, name: "api", sourcePath: "#/services/0" },
          state: "success",
          message: "",
        },
        {
          action: { ...baseAction, name: "worker", sourcePath: "#/services/1" },
          state: "error",
          message: "service quota reached",
        },
        {
          action: { ...baseAction, name: "cron", sourcePath: "#/services/2" },
          state: "created",
          message: "",
        },
      ],
      errors: [
        {
          code: "",
          error: "service quota reached",
          path: "",
          line: 0,
          column: 0,
        },
      ],
    });
    renderDetailPage(PAGE);

    const list = await screen.findByRole("list", { name: "Planned changes" });
    const rows = within(list).getAllByRole("listitem");
    expect(rows).toHaveLength(3);
    expect(within(rows[0]).getByRole("img", { name: "Success" })).toBeVisible();
    expect(rows[0]).toHaveTextContent("api");
    expect(rows[0]).not.toHaveTextContent("service quota reached");

    expect(within(rows[1]).getByRole("img", { name: "Error" })).toBeVisible();
    expect(rows[1]).toHaveTextContent("worker");
    expect(rows[1]).toHaveTextContent("service quota reached");

    expect(
      within(rows[2]).getByRole("img", { name: "Not applied" }),
    ).toBeVisible();
    expect(rows[2]).toHaveTextContent("cron");
    expect(rows[2]).not.toHaveTextContent("service quota reached");
  });

  it("reads Resources already up to date for a plan that changes nothing", async () => {
    blueprintDetailState.blueprint = bp();
    blueprintSyncState.sync = detail({
      state: "success",
      actions: [
        {
          ...detail().actions[0],
          action: { ...detail().actions[0].action, operation: "noop" },
          state: "success",
        },
      ],
    });
    renderDetailPage(PAGE);

    expect(
      await screen.findByText("Resources already up to date"),
    ).toBeVisible();
    expect(
      screen.queryByRole("list", { name: "Planned changes" }),
    ).not.toBeInTheDocument();
  });

  it("shows a failed plan's located errors alone", async () => {
    blueprintDetailState.blueprint = bp();
    blueprintSyncState.sync = detail({
      state: "error",
      actionsRecorded: false,
      actions: [],
      errors: [
        {
          code: "",
          error: "runtime rocket is not supported",
          path: "services[0].runtime",
          line: 4,
          column: 14,
        },
        { code: "", error: "name is required", path: "", line: 0, column: 0 },
      ],
    });
    renderDetailPage(PAGE);

    const errors = await screen.findByTestId("blueprint-sync-errors");
    expect(errors).toHaveTextContent(
      "There were a few problems syncing with your Blueprint:",
    );
    expect(errors).toHaveTextContent(
      "line 4, column 14 · services[0].runtimeruntime rocket is not supported",
    );
    expect(
      screen.queryByTestId("blueprint-sync-actions"),
    ).not.toBeInTheDocument();
  });

  it("reads Render's critical line for a failed sync with neither actions nor errors", async () => {
    blueprintDetailState.blueprint = bp();
    blueprintSyncState.sync = detail({ state: "error", actions: [] });
    renderDetailPage(PAGE);

    expect(await screen.findByRole("alert")).toHaveTextContent(
      "We weren't able to fully sync these resources.",
    );
  });

  it("says an older sync's actions were not recorded, and shows its note", async () => {
    blueprintDetailState.blueprint = bp();
    blueprintSyncState.sync = detail({
      state: "success",
      actionsRecorded: false,
      actions: [],
      note: "Detached old-api (srv-old); it remains running and may continue to incur charges.",
    });
    renderDetailPage(PAGE);

    expect(
      await screen.findByText(/recorded before syncs kept their actions/),
    ).toBeVisible();
    expect(
      screen.getByText(
        "Detached old-api (srv-old); it remains running and may continue to incur charges.",
      ),
    ).toBeVisible();
  });

  it("says a sync that is gone is gone, and links Syncs", async () => {
    blueprintDetailState.blueprint = bp();
    renderDetailPage(PAGE);

    expect(
      await screen.findByText(
        /A planned sync is deleted once a newer plan replaces it, or if it isn.t approved within 24 hours/,
      ),
    ).toBeVisible();
    expect(screen.getByRole("link", { name: "Go to Syncs" })).toHaveAttribute(
      "href",
      SYNCS,
    );
  });

  it("frames the page while the sync loads", async () => {
    blueprintDetailState.blueprint = bp();
    blueprintSyncState.loading = true;
    renderDetailPage(PAGE);

    await screen.findAllByText("hello-go");
    expect(
      document.querySelector('[data-route-skeleton="blueprint-sync"]'),
    ).toBeInTheDocument();
  });

  it("sends /sync with nothing handed over to Syncs", async () => {
    blueprintDetailState.blueprint = bp();
    const router = renderDetailPage("/blueprints/exs-abc123/sync");

    expect(await screen.findByText("No syncs yet.")).toBeVisible();
    expect(router.state.location.pathname).toBe(SYNCS);
  });
});

describe("Manual sync (w3/m678)", () => {
  it("plans a sync and opens its page", async () => {
    blueprintDetailState.blueprint = bp();
    blueprintSyncState.sync = detail();
    const user = userEvent.setup();
    const router = renderDetailPage(SETTINGS);

    await user.click(await manualSync());
    expect(plan).toHaveBeenCalledWith("exs-abc123");
    expect(
      await screen.findByRole("heading", { level: 2, name: "Sync: 0123456" }),
    ).toBeVisible();
    expect(router.state.location.pathname).toBe(
      "/blueprints/exs-abc123/sync/exe-planned",
    );
  });

  // Render's Manual sync is offered whatever the Blueprint's status: a created
  // Blueprint's new plan is approved on its page too.
  it("plans a created Blueprint's sync too", async () => {
    blueprintDetailState.blueprint = bp({ status: "created" });
    renderDetailPage(SYNCS);

    expect(await manualSync()).toBeEnabled();
  });

  it("opens a page saying Resources already up to date for a plan with no changes", async () => {
    plan.mockResolvedValueOnce({
      status: "no_changes",
      warnings: [
        {
          code: "",
          error: '"prefix" does nothing here',
          path: "services[1].envVars[0].fromService.prefix",
          line: 13,
          column: 11,
        },
      ],
    });
    blueprintDetailState.blueprint = bp();
    const user = userEvent.setup();
    const router = renderDetailPage(SYNCS);

    await user.click(await manualSync());
    expect(
      await screen.findByText("Resources already up to date"),
    ).toBeVisible();
    // No sync keeps this plan's warnings, so it hands them over too.
    expect(screen.getByRole("status")).toHaveTextContent(
      'line 13, column 11 · services[1].envVars[0].fromService.prefix"prefix" does nothing here',
    );
    expect(
      screen.getByRole("heading", { level: 2, name: "Sync" }),
    ).toBeVisible();
    expect(router.state.location.pathname).toBe("/blueprints/exs-abc123/sync");
  });

  it("shows a refused plan in Render's dismissible Sync Error banner", async () => {
    plan.mockResolvedValueOnce({
      status: "error",
      reason: "Blueprint file not found on branch main",
    });
    blueprintDetailState.blueprint = bp();
    const user = userEvent.setup();
    const router = renderDetailPage(SYNCS);

    await user.click(await manualSync());
    const banner = await screen.findByTestId("blueprint-sync-error");
    expect(banner).toHaveTextContent("Sync Error");
    expect(banner).toHaveTextContent("Blueprint file not found on branch main");
    expect(router.state.location.pathname).toBe(SYNCS);
    await user.click(within(banner).getByRole("button", { name: "Dismiss" }));
    expect(
      screen.queryByTestId("blueprint-sync-error"),
    ).not.toBeInTheDocument();
  });

  // w2/m269: links carry the API's exs- id; a bookmarked blp- URL still
  // opens, plans by the exs- id and keeps its spelling.
  it.each([
    ["exs-db136288mmqc73d4hpug", "exs-db136288mmqc73d4hpug"],
    ["blp-db136288mmqc73d4hpug", "exs-db136288mmqc73d4hpug"],
  ])("plans /blueprints/%s by %s", async (urlId, apiId) => {
    blueprintDetailState.blueprint = bp({ id: apiId });
    blueprintSyncState.sync = detail();
    const user = userEvent.setup();
    const router = renderDetailPage(urlId);

    await user.click(await manualSync());
    expect(plan).toHaveBeenCalledWith(apiId);
    await screen.findByRole("heading", { level: 2, name: "Sync: 0123456" });
    expect(router.state.location.pathname).toBe(
      `/blueprints/${urlId}/sync/exe-planned`,
    );
  });
});

describe("BlueprintDetailPage", () => {
  // w8/m153: the header names the suffix beside the name, outside the heading.
  it("shows the resource suffix of a Blueprint created as a separate set", async () => {
    blueprintDetailState.blueprint = bp({ resourceSuffix: "ab12" });
    renderDetailPage();

    const heading = await screen.findByRole("heading", { level: 1 });
    expect(heading).toHaveTextContent(/^hello-go$/);
    const suffix = screen.getByTitle("Resource name suffix");
    expect(suffix).toHaveTextContent("-ab12");
    expect(heading.parentElement).toContainElement(suffix);
  });

  // w3/m706: Render's Blueprint draws Page not found in place.
  it("draws Page not found in place for a dead blueprint id", async () => {
    blueprintDetailState.blueprint = null;
    const router = renderDetailPage("blp-missing");

    expect(
      await screen.findByRole("heading", { name: "Page not found" }),
    ).toBeInTheDocument();
    expect(screen.getByText("blp-missing")).toBeInTheDocument();
    expect(router.state.location.pathname).toBe("/blueprints/blp-missing");
    expect(screen.queryByText("services home")).not.toBeInTheDocument();
  });

  it("draws An error occurred, never Page not found, when the query fails", async () => {
    blueprintDetailState.blueprint = null;
    blueprintDetailState.error = new Error("bex-api unreachable");
    const router = renderDetailPage("blp-missing");

    expect(
      await screen.findByRole("heading", { name: "An error occurred" }),
    ).toBeInTheDocument();
    expect(router.state.location.pathname).toBe("/blueprints/blp-missing");
  });
});

/** A refusal from bex-api's GraphQL with its code, as Apollo throws it. */
function refusedWith(code: string, message: string) {
  return new CombinedGraphQLErrors({
    data: null,
    errors: [{ message, extensions: { code } }],
  });
}

// w3/m679: Render's Settings card (Blueprint Name, Auto Sync, Branch,
// Blueprint Path), its refusals in Render's words, and Disconnect Blueprint
// with Render's modal (docs/render-artifacts/blueprint-pages.md).
describe("a Blueprint's Settings (w3/m679)", () => {
  const settingsCard = async () =>
    (
      await screen.findByRole("heading", { level: 2, name: "Settings" })
    ).closest("[data-slot=card]") as HTMLElement;
  const editRow = async (
    user: ReturnType<typeof userEvent.setup>,
    label: string,
  ) => user.click(await screen.findByRole("button", { name: `Edit ${label}` }));
  const save = () => screen.getByRole("button", { name: "Save changes" });

  it("is Render's one Settings card, its rows in Render's order and words", async () => {
    blueprintDetailState.blueprint = bp();
    renderDetailPage(SETTINGS);

    const card = await settingsCard();
    // The card heads the page: no second Settings heading above it.
    expect(
      screen.getAllByRole("heading", { level: 2, name: "Settings" }),
    ).toHaveLength(1);
    const labels = [
      ...card.querySelectorAll(
        "[data-slot=card-content] > .space-y-2 > div:first-child > div:first-child",
      ),
    ].map((label) => label.textContent);
    expect(labels).toEqual([
      "Blueprint Name",
      "Auto Sync",
      "Branch",
      "Blueprint Path",
    ]);
    for (const help of [
      "A unique name for your Blueprint.",
      'Automatically sync changes to your Blueprint file? Select "No" to handle syncs manually.',
      "The Git branch to build and deploy.",
      "The path to the Blueprint file in your repo (e.g., infra/render.yaml). Defaults to render.yaml at the root of your repository.",
    ]) {
      expect(within(card).getByText(help)).toBeInTheDocument();
    }
    expect(
      within(card).getByRole("textbox", { name: "Blueprint Name" }),
    ).toHaveValue("hello-go");
    expect(
      within(card).getByRole("combobox", { name: "Auto Sync" }),
    ).toHaveTextContent("Yes");
    expect(within(card).getByRole("combobox", { name: "Branch" })).toHaveValue(
      "main",
    );
    expect(
      within(card).getByRole("textbox", { name: "Blueprint Path" }),
    ).toHaveValue("bex.yml");
    // bex's read-only facts sit below it, then the manifest, Validate and
    // Disconnect Blueprint last.
    const titles = [...document.querySelectorAll("[data-slot=card-title]")].map(
      (title) => title.textContent,
    );
    expect(titles.slice(0, 3)).toEqual([
      "Settings",
      "Details",
      "render.yaml manifest",
    ]);
    expect(
      screen.getByText("https://github.com/example/hello-go"),
    ).toBeInTheDocument();
    const disconnectButton = screen.getByRole("button", {
      name: "Disconnect Blueprint",
    });
    expect(
      card.compareDocumentPosition(disconnectButton) &
        Node.DOCUMENT_POSITION_FOLLOWING,
    ).toBeTruthy();
  });

  it("reads Auto Sync No for a paused Blueprint, and saves only Auto Sync", async () => {
    // Render reads the status: paused reads No whatever autoSync says.
    blueprintDetailState.blueprint = bp({ status: "paused", autoSync: true });
    const user = userEvent.setup();
    renderDetailPage(SETTINGS);

    const autoSync = await screen.findByRole("combobox", { name: "Auto Sync" });
    expect(autoSync).toHaveTextContent("No");
    await editRow(user, "Auto Sync");
    await user.click(autoSync);
    await user.click(await screen.findByRole("option", { name: "Yes" }));
    await user.click(save());
    expect(update).toHaveBeenCalledWith("exs-abc123", { autoSync: true });
  });

  it("saves only the name, and refuses an empty or taken one at the field", async () => {
    blueprintDetailState.blueprint = bp();
    const user = userEvent.setup();
    renderDetailPage(SETTINGS);

    await editRow(user, "Blueprint Name");
    const name = screen.getByRole("textbox", { name: "Blueprint Name" });
    await user.clear(name);
    expect(screen.getByRole("alert")).toHaveTextContent(/^Required$/);
    expect(save()).toBeDisabled();

    update.mockResolvedValueOnce({
      ok: false,
      error: refusedWith(
        "BLUEPRINT_NAME_TAKEN",
        'a Blueprint named "taken" already exists in this workspace',
      ),
    });
    await user.type(name, "taken");
    await user.click(save());
    expect(update).toHaveBeenCalledWith("exs-abc123", { name: "taken" });
    expect(await screen.findByRole("alert")).toHaveTextContent(
      /^Name already in use$/,
    );
    // The row stays open on the refused name, which cannot be sent again.
    expect(save()).toBeDisabled();
    await user.type(name, "-2");
    expect(screen.queryByRole("alert")).not.toBeInTheDocument();
    await user.click(save());
    expect(update).toHaveBeenLastCalledWith("exs-abc123", { name: "taken-2" });
    expect(
      await screen.findByRole("button", { name: "Edit Blueprint Name" }),
    ).toBeInTheDocument();
  });

  it("reads Name already in use and holds Save as a taken name is typed, without saving", async () => {
    blueprintDetailState.blueprint = bp();
    const user = userEvent.setup();
    renderDetailPage(SETTINGS);

    await editRow(user, "Blueprint Name");
    const name = screen.getByRole("textbox", { name: "Blueprint Name" });
    nameExistsState.taken = true;
    await user.clear(name);
    await user.type(name, "taken");

    expect(screen.getByRole("alert")).toHaveTextContent(
      /^Name already in use$/,
    );
    expect(save()).toBeDisabled();
    expect(update).not.toHaveBeenCalled();
  });

  it("moves the Blueprint to a branch from the repository's branches", async () => {
    blueprintDetailState.blueprint = bp();
    const user = userEvent.setup();
    renderDetailPage(SETTINGS);

    // The branches are read once Branch is edited, as Render's picker does.
    await settingsCard();
    expect(readBranches).not.toHaveBeenCalledWith(bp().repo);
    await editRow(user, "Branch");
    expect(readBranches).toHaveBeenLastCalledWith(bp().repo);
    const branch = screen.getByRole("combobox", { name: "Branch" });
    await user.clear(branch);
    await user.click(await screen.findByRole("option", { name: "staging" }));
    await user.click(save());
    expect(update).toHaveBeenCalledWith("exs-abc123", { branch: "staging" });
    expect(
      await screen.findByRole("button", { name: "Edit Branch" }),
    ).toBeInTheDocument();
  });

  it.each([
    [
      "file_not_found",
      "The Blueprint file was not found on the branch.",
      'Blueprint file "bex.yml" not found on "staging" branch. Please check that the file exists on this branch.',
    ],
    [
      "branch_not_found",
      "The branch does not exist in this repository.",
      "Branch not found in this repository. Choose another branch.",
    ],
  ])(
    "refuses a branch with %s in Render's words and saves nothing",
    async (code, message, sentence) => {
      blueprintDetailState.blueprint = bp();
      update.mockResolvedValueOnce({
        ok: false,
        error: refusedWith(code, message),
      });
      const user = userEvent.setup();
      renderDetailPage(SETTINGS);

      await editRow(user, "Branch");
      const branch = screen.getByRole("combobox", { name: "Branch" });
      await user.clear(branch);
      await user.type(branch, "staging");
      await user.click(save());
      expect(await screen.findByRole("alert")).toHaveTextContent(sentence);
      expect(save()).toBeDisabled();
    },
  );

  it.each([
    [
      "the file is not at the path",
      refusedWith(
        "file_not_found",
        "The Blueprint file was not found on the branch.",
      ),
      'Blueprint file "infra/render.yaml" not found on "main" branch. Please check that the file exists on this branch.',
    ],
    [
      "the server refuses for another reason",
      refusedWith(
        "unavailable",
        "Could not reach GitHub to read the Blueprint file. Try again in a few minutes.",
      ),
      "Could not reach GitHub to read the Blueprint file. Try again in a few minutes.",
    ],
    [
      "the request fails with no reason",
      new Error("Failed to fetch"),
      "Failed to update Blueprint. Please try again.",
    ],
  ])("refuses a path when %s at the field", async (_, error, sentence) => {
    blueprintDetailState.blueprint = bp();
    update.mockResolvedValueOnce({ ok: false, error });
    const user = userEvent.setup();
    renderDetailPage(SETTINGS);

    await editRow(user, "Blueprint Path");
    const path = screen.getByRole("textbox", { name: "Blueprint Path" });
    await user.clear(path);
    await user.type(path, "infra/render.yaml");
    await user.click(save());
    expect(update).toHaveBeenCalledWith("exs-abc123", {
      path: "infra/render.yaml",
    });
    expect(await screen.findByRole("alert")).toHaveTextContent(sentence);
  });

  it("checks a path's shape before sending it", async () => {
    blueprintDetailState.blueprint = bp();
    const user = userEvent.setup();
    renderDetailPage(SETTINGS);

    await editRow(user, "Blueprint Path");
    const path = screen.getByRole("textbox", { name: "Blueprint Path" });
    await user.clear(path);
    await user.type(path, "../escape.yaml");
    expect(screen.getByRole("alert")).toHaveTextContent(
      /clean repository-relative/,
    );
    expect(save()).toBeDisabled();
    expect(update).not.toHaveBeenCalled();
  });

  it("shows a role that cannot change the Blueprint its rows read-only with the reason", async () => {
    vi.mocked(useCapabilities).mockReturnValue(viewerCapabilities());
    blueprintDetailState.blueprint = bp();
    renderDetailPage(SETTINGS);

    const card = await settingsCard();
    expect(within(card).queryAllByRole("button", { name: /^Edit / })).toEqual(
      [],
    );
    expect(within(card).getAllByText(CREATE_REASON)).toHaveLength(4);
    expect(
      screen.getByRole("button", { name: "Disconnect Blueprint" }),
    ).toBeDisabled();
  });

  it("asks with Render's modal: Cancel keeps the Blueprint", async () => {
    blueprintDetailState.blueprint = bp();
    const user = userEvent.setup();
    const router = renderDetailPage(SETTINGS);

    await user.click(
      await screen.findByRole("button", { name: "Disconnect Blueprint" }),
    );
    const dialog = await screen.findByRole("alertdialog", {
      name: "Disconnect Blueprint",
    });
    expect(dialog).toHaveTextContent(
      "Resources will no longer sync automatically from your Blueprint file.",
    );
    expect(dialog).toHaveTextContent(
      "This will not delete the file itself. This will not delete the managed resources. You can always connect your file later from the Blueprint page.",
    );
    expect(dialog).toHaveTextContent(
      "Are you sure you want to disconnect your Blueprint spec hello-go?",
    );
    expect(within(dialog).getByText("hello-go").tagName).toBe("STRONG");
    await user.click(within(dialog).getByRole("button", { name: "Cancel" }));
    expect(screen.queryByRole("alertdialog")).not.toBeInTheDocument();
    expect(disconnect).not.toHaveBeenCalled();
    expect(router.state.location.pathname).toBe(SETTINGS);
  });

  it("keeps a refused disconnect in the modal", async () => {
    blueprintDetailState.blueprint = bp();
    disconnect.mockResolvedValueOnce(
      "A sync is currently applying — retry disconnect after it settles",
    );
    const user = userEvent.setup();
    const router = renderDetailPage(SETTINGS);

    await user.click(
      await screen.findByRole("button", { name: "Disconnect Blueprint" }),
    );
    const dialog = await screen.findByRole("alertdialog");
    await user.click(
      within(dialog).getByRole("button", { name: "Disconnect Blueprint" }),
    );
    expect(await within(dialog).findByRole("alert")).toHaveTextContent(
      "A sync is currently applying — retry disconnect after it settles",
    );
    expect(screen.getByRole("alertdialog")).toBeInTheDocument();
    expect(router.state.location.pathname).toBe(SETTINGS);
  });
});

// w4/m220 (a822): Blueprint list labels stacked vertically in a 180–220px
// mobile header; they now stay on one line (36px, browser-measured).
it("keeps every Blueprint column label on one line (w4/m220)", async () => {
  blueprintsState.blueprints = [bp({ name: "hello-go" })];
  renderBlueprintsPage();
  await screen.findByText("hello-go");
  for (const header of screen.getAllByRole("columnheader")) {
    expect(header).toHaveClass("whitespace-nowrap");
  }
});
