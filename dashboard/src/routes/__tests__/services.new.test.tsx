import { createHash } from "node:crypto";
import {
  describe,
  it,
  expect,
  vi,
  afterEach,
  beforeAll,
  beforeEach,
  onTestFinished,
} from "vitest";
import { within, act, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { ApolloClient, ApolloLink, InMemoryCache } from "@apollo/client";
import { ApolloProvider } from "@apollo/client/react";
import i18n, { switchLanguage } from "@/i18n/init";
import { SUPPORTED_LANGUAGES } from "@/i18n/config";
import {
  HeadContent,
  Outlet,
  RouterProvider,
  createRouter,
  createRootRoute,
  createRoute,
  createMemoryHistory,
  useSearch,
  type AnyRouter,
} from "@tanstack/react-router";
import { NewServicePage } from "@/features/services/pages/new-service-page";
import { CREATE_PLAN_ROWS } from "@/common/components/compute-plan-list";
import { translatedTitleHead } from "@/common/lib/document-head";
import {
  DEFAULT_SERVICE_TYPE,
  parseNewServiceSearch,
  serviceTypeCreateCopy,
  type ServiceType,
} from "@/features/services/lib/create-context";
import type { InstanceTypeView } from "@/features/services/hooks/use-instance-types";
import type { RepoView } from "@/features/services/hooks/use-repos";
import type { RegistryCredentialView } from "@/features/registry-credentials/types";
import type { UseCreateServiceResult } from "@/features/services/hooks/use-create-service";
import type { EnvGroupView } from "@/features/env-groups/types";
import type { BranchCheck } from "@/features/git/lib/branch-lookup";
import {
  answerDefaultDataCenter,
  expectDataCenterRowAndNoRegion,
} from "@/test/mocks/data-center";
import { expectEnterCreatesOnce, held } from "@/test/enter-creates-once";
import { expectPressMarksFields } from "@/test/press-marks-fields";
import { holdRepoRuntimes } from "@/test/repo-runtimes";

// The form tells Apollo's cache about its create (useFirstProject); its reads
// are mocked below, but for the repository's runtime (`holdRepoRuntimes`).
const client = new ApolloClient({
  link: ApolloLink.empty(),
  cache: new InMemoryCache(),
});

beforeAll(() => {
  if (!Element.prototype.hasPointerCapture) {
    Element.prototype.hasPointerCapture = () => false;
  }
  if (!Element.prototype.releasePointerCapture) {
    Element.prototype.releasePointerCapture = () => {};
  }
});

// ── mocks ────────────────────────────────────────────────────────────────────

const instanceTypesState: {
  instanceTypes: InstanceTypeView[];
  loading: boolean;
  error: Error | undefined;
  byID: (id: string | null | undefined) => InstanceTypeView | undefined;
  retry: () => Promise<void>;
  retrying: boolean;
} = {
  instanceTypes: [],
  loading: false,
  error: undefined,
  byID: () => undefined,
  retry: vi.fn(async () => undefined),
  retrying: false,
};

// Render's image check (w1/m673) reads a registry through Apollo, which these
// tests do not render; the stand-in answers at once.
vi.mock(
  "@/features/services/hooks/use-image-check",
  async (importOriginal) => ({
    ...(await importOriginal<
      typeof import("@/features/services/hooks/use-image-check")
    >()),
    useImageCheck: (await import("@/test/image-check")).fakeUseImageCheck,
  }),
);

vi.mock("@/features/services/hooks/use-instance-types", () => ({
  useInstanceTypes: () => instanceTypesState,
}));

// A repository's runtime is asked for in a workspace, which only the tests of
// it select.
const workspaceState: { currentWorkspaceId: string | null } = {
  currentWorkspaceId: null,
};
vi.mock("@/features/workspaces/context/hooks", async (importOriginal) => {
  const { useWorkspace } =
    await importOriginal<
      typeof import("@/features/workspaces/context/hooks")
    >();
  return { useWorkspace: () => ({ ...useWorkspace(), ...workspaceState }) };
});

// Render's branch reads (w2/m863): a repository bex cannot read unless a test
// answers otherwise.
const checkBranch = vi.fn(
  async (_repo: string, _branch: string): Promise<BranchCheck> => ({
    status: "unchecked",
  }),
);
const refBranch = vi.fn(
  async (_repo: string, _ref: string): Promise<string | null> => null,
);
vi.mock("@/features/git/hooks/use-branch-lookup", () => ({
  useBranchLookup: () => ({ checkBranch, refBranch }),
}));

const create = vi.fn();
const clearNameConflict = vi.fn();
const createServiceState: {
  capLimit: string | null;
  freeHoursExhausted: boolean;
  nameConflict: boolean;
} = {
  capLimit: null,
  freeHoursExhausted: false,
  nameConflict: false,
};
vi.mock("@/features/services/hooks/use-create-service", () => ({
  useCreateService: (): UseCreateServiceResult => ({
    create,
    dryRun: vi.fn(),
    busy: false,
    capLimit: createServiceState.capLimit,
    freeHoursExhausted: createServiceState.freeHoursExhausted,
    nameConflict: createServiceState.nameConflict,
    clearNameConflict,
    imageRefusal: null,
    clearImageRefusal: vi.fn(),
    refusedRepo: null,
  }),
}));

const nameAvailabilityState: {
  taken: boolean;
  suggestion: string | null;
  checking: boolean;
} = { taken: false, suggestion: null, checking: false };
vi.mock("@/features/services/hooks/use-service-name-availability", () => ({
  useServiceNameAvailability: () => nameAvailabilityState,
}));

const reposState: {
  repos: RepoView[];
  loading: boolean;
  error: Error | undefined;
} = { repos: [], loading: false, error: undefined };

vi.mock("@/features/services/hooks/use-repos", () => ({
  useRepos: () => ({ ...reposState, refetch: vi.fn() }),
}));

const buildSourcesState: {
  sources: Array<{
    id: string;
    name: string;
    source: string;
    kind: "git" | "image";
    branch?: string | null;
    /** The git source's Render region, which an option once carried. */
    region?: string | null;
    nativeRuntime: "node" | "python" | null;
  }>;
  loading: boolean;
  error: Error | undefined;
} = { sources: [], loading: false, error: undefined };
vi.mock(
  "@/features/services/hooks/use-build-sources",
  async (importOriginal) => ({
    ...(await importOriginal<
      typeof import("@/features/services/hooks/use-build-sources")
    >()),
    useBuildSources: () => buildSourcesState,
  }),
);

const connectionState: {
  connections: Array<{
    accountLogin: string;
    installationId: number;
    createdAt: string;
    installUrl: string;
  }>;
  loading: boolean;
} = { connections: [], loading: false };

vi.mock("@/features/git/hooks/use-git-connection", () => ({
  // GitCredentialsMenu (w8/m31) reads the full list.
  useGitConnections: () => ({
    ...connectionState,
    connected: connectionState.connections.length > 0,
    error: undefined,
    refetch: vi.fn(),
  }),
  // ServiceSourcePicker reads the singular view for its disconnected gate.
  useGitConnection: () => {
    const first = connectionState.connections[0];
    return {
      connection: {
        connected: connectionState.connections.length > 0,
        accountLogin: first?.accountLogin ?? "",
        installUrl: first?.installUrl ?? "",
      },
      loading: connectionState.loading,
      refetch: vi.fn(),
    };
  },
}));

// The single connect entry (chooser mode, ADR078 §3b) every starting point
// offers; the install-first useConnectGit is the chooser's alone.
const connectGit = vi.fn();
vi.mock("@/features/git/hooks/use-connect-git", () => ({
  useConnectGitAccount: () => ({ connect: connectGit, busy: false }),
}));
vi.mock("@/features/git/hooks/use-disconnect-git", () => ({
  useDisconnectGit: () => ({ disconnect: vi.fn(), busy: false }),
}));

const PRIVATE_REGISTRY_CREDENTIAL: RegistryCredentialView = {
  id: "rgc-private",
  name: "Private GHCR",
  registry: "GITHUB",
  host: "ghcr.io",
  username: "robot",
  expiresAt: null,
  status: "active",
  createdByEmail: null,
  createdAt: null,
  updatedAt: null,
};
const registryCredentialsState: {
  credentials: RegistryCredentialView[];
  loading: boolean;
} = {
  credentials: [PRIVATE_REGISTRY_CREDENTIAL],
  loading: false,
};

vi.mock(
  "@/features/registry-credentials/hooks/use-registry-credentials",
  () => ({
    useRegistryCredentials: () => ({
      ...registryCredentialsState,
      error: undefined,
      refetch: vi.fn(),
    }),
  }),
);

// The Credential dropdown's Add credential dialog (w4/m670): a create lands
// in the list the dropdown reads, as the refetch would bring it.
const createRegistryCredential = vi.fn(
  async (input: { name?: string; registry?: string }) => {
    registryCredentialsState.credentials = [
      ...registryCredentialsState.credentials,
      {
        ...PRIVATE_REGISTRY_CREDENTIAL,
        id: "rgc-added",
        name: input.name ?? "",
      },
    ];
    return "rgc-added";
  },
);
vi.mock(
  "@/features/registry-credentials/hooks/use-create-registry-credential",
  () => ({
    useCreateRegistryCredential: () => ({
      create: createRegistryCredential,
      busy: false,
    }),
  }),
);

const projectsState = {
  projects: [
    {
      id: "prj-platform",
      name: "Platform",
      ownerId: "tea-1",
      serviceIds: [],
      databaseIds: [],
      keyValueIds: [],
    },
  ],
};
vi.mock("@/features/projects/hooks/use-projects", () => ({
  useProjects: () => ({ ...projectsState, loading: false }),
}));

const environmentsState: {
  environments: Array<Record<string, unknown>>;
  error?: Error;
} = {
  environments: [
    {
      id: "env-production",
      projectId: "prj-platform",
      name: "Production",
      ownerId: "tea-1",
      createdAt: null,
      serviceIds: [],
      databaseIds: [],
      keyValueIds: [],
      protectedStatus: "unprotected",
      networkIsolationEnabled: false,
      ipAllowList: [],
    },
  ],
};
vi.mock("@/features/environments/hooks/use-environments", () => ({
  useEnvironments: () => ({ ...environmentsState, loading: false }),
}));

const envGroupsState: {
  groups: EnvGroupView[];
  loading: boolean;
  error: Error | undefined;
} = { groups: [], loading: false, error: undefined };
const refetchEnvGroups = vi.fn(async () => envGroupsState.groups);
vi.mock("@/features/env-groups/hooks/use-env-groups", () => ({
  useEnvGroups: () => ({ ...envGroupsState, refetch: refetchEnvGroups }),
}));

// ── fixtures ─────────────────────────────────────────────────────────────────

const FREE: InstanceTypeView = {
  id: "free",
  name: "Free",
  cpu: "0.1",
  memory: "512Mi",
  monthlyUsd: "0.00",
  available: true,
  unavailableReason: "",
};
const STARTER: InstanceTypeView = {
  id: "starter",
  name: "Starter",
  cpu: "0.5",
  memory: "1Gi",
  monthlyUsd: "4.90",
  available: true,
  unavailableReason: "",
};

const REPO: RepoView = {
  id: 1001,
  fullName: "acme-corp/web-frontend",
  private: false,
  defaultBranch: "main",
  htmlUrl: "https://github.com/acme-corp/web-frontend",
  cloneUrl: "https://github.com/acme-corp/web-frontend.git",
  accountLogin: "acme-corp",
};

// ── helpers ───────────────────────────────────────────────────────────────────

/** The page at a stand-in route: its type comes from `?type=` here, as it
 *  comes from the path (/web/new …) in the app — same prop, same page. */
function TestPage() {
  const search = parseNewServiceSearch(
    useSearch({ strict: false }) as Record<string, unknown>,
  );
  return (
    <NewServicePage
      serviceType={search.type ?? DEFAULT_SERVICE_TYPE}
      search={search}
    />
  );
}

/** Holds the new service's page while it loads. */
let opening: Promise<void> | undefined;

function renderPage(initialEntry = "/") {
  const rootRoute = createRootRoute();
  const newRoute = createRoute({
    getParentRoute: () => rootRoute,
    path: "/",
    component: TestPage,
    validateSearch: parseNewServiceSearch,
  });
  const serviceRoute = createRoute({
    getParentRoute: () => rootRoute,
    path: "/services/$serviceId",
    component: () => <div>service landing</div>,
  });
  const deployRoute = createRoute({
    getParentRoute: () => rootRoute,
    path: "/services/$serviceId/deploys/$deployId",
    loader: () => opening,
    component: () => <div>deploy landing</div>,
  });
  const staticDeployRoute = createRoute({
    getParentRoute: () => rootRoute,
    path: "/static/$serviceId/deploys/$deployId",
    component: () => <div>deploy landing</div>,
  });
  const router = createRouter({
    routeTree: rootRoute.addChildren([
      newRoute,
      serviceRoute,
      deployRoute,
      staticDeployRoute,
    ]),
    history: createMemoryHistory({ initialEntries: [initialEntry] }),
    context: { client: {} as never, session: null },
  });
  return {
    ...render(
      <ApolloProvider client={client}>
        <RouterProvider router={router} />
      </ApolloProvider>,
    ),
    router,
  };
}

/** Like renderPage, but with the real route's head() resolver and a root that
 *  renders HeadContent — so document.title tracks ?type= exactly as in the app
 *  (w6/045). */
function renderPageWithHead(initialEntry = "/") {
  const rootRoute = createRootRoute({
    component: () => (
      <>
        <HeadContent />
        <Outlet />
      </>
    ),
  });
  const newRoute = createRoute({
    getParentRoute: () => rootRoute,
    path: "/",
    component: TestPage,
    validateSearch: parseNewServiceSearch,
    // The tab title follows the type, as the create routes' heads do.
    head: ({ match }) =>
      translatedTitleHead(
        serviceTypeCreateCopy(match.search?.type).titleKey,
        match,
      ),
  });
  const router = createRouter({
    routeTree: rootRoute.addChildren([newRoute]),
    history: createMemoryHistory({ initialEntries: [initialEntry] }),
    context: { client: {} as never, session: null },
  });
  return {
    ...render(
      <ApolloProvider client={client}>
        <RouterProvider router={router} />
      </ApolloProvider>,
    ),
    router,
  };
}

/** The breadcrumb type switcher's move (dashboard-breadcrumbs.tsx) between
 *  the create paths, played here on the stand-in route's `?type=`: the page
 *  stays mounted and keeps the other search params. */
async function chooseType(router: AnyRouter, type: ServiceType) {
  await act(() =>
    router.navigate({
      to: ".",
      search: (prev: Record<string, unknown>) => ({ ...prev, type }),
      replace: true,
    }),
  );
}

/** Picks the connected repository, which reveals the settings. */
async function pickRepo(user: ReturnType<typeof userEvent.setup>) {
  await user.click(
    await screen.findByRole("button", { name: /acme-corp\/web-frontend/ }),
  );
}

/** Opens the collapsed Advanced card. */
async function openAdvanced(user: ReturnType<typeof userEvent.setup>) {
  await user.click(screen.getByRole("button", { name: "Advanced" }));
}

// ── setup ─────────────────────────────────────────────────────────────────────

beforeEach(() => {
  opening = undefined;
  instanceTypesState.instanceTypes = [FREE, STARTER];
  instanceTypesState.loading = false;
  instanceTypesState.error = undefined;
  reposState.repos = [REPO];
  connectionState.connections = [
    {
      accountLogin: "acme-corp",
      installationId: 42,
      createdAt: "2026-08-29T00:00:00Z",
      installUrl: "https://github.com/settings/installations/42",
    },
  ];
  connectionState.loading = false;
  connectGit.mockReset();
  checkBranch.mockClear();
  refBranch.mockClear();
  create.mockReset();
  create.mockResolvedValue({
    id: "srv-abc123",
    deployId: "dep-first",
  });
  clearNameConflict.mockReset();
  createServiceState.capLimit = null;
  createServiceState.freeHoursExhausted = false;
  createServiceState.nameConflict = false;
  nameAvailabilityState.taken = false;
  nameAvailabilityState.suggestion = null;
  nameAvailabilityState.checking = false;
  registryCredentialsState.credentials = [PRIVATE_REGISTRY_CREDENTIAL];
  registryCredentialsState.loading = false;
  createRegistryCredential.mockClear();
  envGroupsState.groups = [];
  envGroupsState.loading = false;
  envGroupsState.error = undefined;
  refetchEnvGroups.mockClear();
  projectsState.projects = [
    {
      id: "prj-platform",
      name: "Platform",
      ownerId: "tea-1",
      serviceIds: [],
      databaseIds: [],
      keyValueIds: [],
    },
  ];
  environmentsState.environments = [
    {
      id: "env-production",
      projectId: "prj-platform",
      name: "Production",
      ownerId: "tea-1",
      createdAt: null,
      serviceIds: [],
      databaseIds: [],
      keyValueIds: [],
      protectedStatus: "unprotected",
      networkIsolationEnabled: false,
      ipAllowList: [],
    },
  ];
});

// ── tests ─────────────────────────────────────────────────────────────────────

describe("NewServicePage", () => {
  describe("source tabs", () => {
    it("defaults to the GitHub tab and shows the repo list", async () => {
      renderPage();
      expect(
        await screen.findByPlaceholderText("Search repositories…"),
      ).toBeInTheDocument();
      expect(screen.getByText("acme-corp/web-frontend")).toBeInTheDocument();
    });

    it("switches to Public Git URL tab and shows the URL input", async () => {
      const user = userEvent.setup();
      renderPage();
      await user.click(
        await screen.findByRole("tab", { name: /Public Git URL/i }),
      );
      expect(
        screen.getByPlaceholderText("https://github.com/you/your-repo"),
      ).toBeInTheDocument();
    });

    // w4/576: a GitHub folder page splits into its repository, branch and
    // folder; a file page is refused.
    it("splits a pasted GitHub folder page into repository, branch and root directory", async () => {
      const user = userEvent.setup();
      renderPage();
      await user.click(
        await screen.findByRole("tab", { name: /Public Git URL/i }),
      );
      const url = screen.getByPlaceholderText(
        "https://github.com/you/your-repo",
      );
      await user.click(url);
      await user.paste(
        "https://github.com/bex-co/bex/tree/main/examples/hello-go",
      );
      await user.tab();
      expect(url).toHaveValue("https://github.com/bex-co/bex");
      expect(screen.getByLabelText(/^Branch/)).toHaveValue("main");
      expect(screen.getByLabelText(/^Root Directory/)).toHaveValue(
        "examples/hello-go",
      );
      expect(screen.getByLabelText(/^Name/)).toHaveValue("bex");

      await user.clear(url);
      await user.paste("https://github.com/bex-co/bex/blob/main/README.md");
      expect(screen.getByRole("alert")).toHaveTextContent(
        "Use the repository URL, not a file page",
      );
    });

    it("switches to Existing Image tab and shows the image input", async () => {
      const user = userEvent.setup();
      renderPage();
      await user.click(
        await screen.findByRole("tab", { name: /Existing Image/i }),
      );
      expect(
        screen.getByPlaceholderText("docker.io/library/nginx:latest"),
      ).toBeInTheDocument();
    });
  });

  // w8/m32: a static site builds from a Git repo (ADR029) — the Docker source
  // must be unreachable for it while the four image-valid types keep all
  // three tabs.
  describe("static site source gating", () => {
    it("offers no Existing Image tab on the static-site deep link", async () => {
      renderPage("/?type=static_site");
      expect(
        await screen.findByRole("tab", { name: /GitHub/i }),
      ).toBeInTheDocument();
      expect(
        screen.getByRole("tab", { name: /Public Git URL/i }),
      ).toBeInTheDocument();
      expect(
        screen.queryByRole("tab", { name: /Existing Image/i }),
      ).not.toBeInTheDocument();
      expect(
        screen.queryByPlaceholderText("docker.io/library/nginx:latest"),
      ).not.toBeInTheDocument();
    });

    it("keeps the Existing Image tab for the four image-valid types", async () => {
      const { router } = renderPage();
      await screen.findByRole("tab", { name: /GitHub/i });
      for (const type of [
        "web_service",
        "private_service",
        "background_worker",
        "cron_job",
      ] as const) {
        await chooseType(router, type);
        expect(
          screen.getByRole("tab", { name: /Existing Image/i }),
        ).toBeInTheDocument();
      }
    });

    it("returns to the GitHub tab when Static Site is chosen from the image tab", async () => {
      const user = userEvent.setup();
      const { router } = renderPage();
      await user.click(
        await screen.findByRole("tab", { name: /Existing Image/i }),
      );
      expect(
        screen.getByPlaceholderText("docker.io/library/nginx:latest"),
      ).toBeInTheDocument();

      await chooseType(router, "static_site");
      expect(
        screen.queryByRole("tab", { name: /Existing Image/i }),
      ).not.toBeInTheDocument();
      expect(
        screen.queryByPlaceholderText("docker.io/library/nginx:latest"),
      ).not.toBeInTheDocument();
      // The selection fell back to GitHub — the repo list is visible again.
      expect(
        screen.getByPlaceholderText("Search repositories…"),
      ).toBeInTheDocument();
    });
  });

  describe("repo picker", () => {
    it("auto-fills service name from selected repo slug", async () => {
      const user = userEvent.setup();
      renderPage();
      await user.click(
        await screen.findByRole("button", { name: /acme-corp\/web-frontend/ }),
      );
      expect(screen.getByLabelText("Name")).toHaveValue("web-frontend");
    });

    // w3-routine/323: the first repository's branch stayed for the second,
    // which was then refused, or built if it had a branch of that name.
    it("takes each picked repository's default branch, over a typed name", async () => {
      reposState.repos = [
        { ...REPO, defaultBranch: "master" },
        {
          ...REPO,
          id: 1002,
          fullName: "acme-corp/api",
          htmlUrl: "https://github.com/acme-corp/api",
          cloneUrl: "https://github.com/acme-corp/api.git",
        },
      ];
      const user = userEvent.setup();
      renderPage();
      await pickRepo(user);
      expect(screen.getByLabelText(/^Branch/)).toHaveValue("master");
      await user.type(screen.getByLabelText(/^Name/), "-2");

      const edit = () => screen.getByRole("button", { name: "Change source" });
      await user.click(edit());
      await user.click(screen.getByRole("button", { name: /acme-corp\/api/ }));
      expect(screen.getByLabelText(/^Branch/)).toHaveValue("main");

      // The same repository again keeps the branch typed for it.
      await user.clear(screen.getByLabelText(/^Branch/));
      await user.type(screen.getByLabelText(/^Branch/), "dev");
      await user.click(edit());
      await user.click(screen.getByRole("button", { name: /acme-corp\/api/ }));
      await user.click(screen.getByRole("button", { name: /^Deploy / }));
      await waitFor(() =>
        expect(create).toHaveBeenCalledWith(
          expect.objectContaining({
            name: "api",
            repo: "https://github.com/acme-corp/api.git",
            branch: "dev",
          }),
        ),
      );
    });

    it("shows connect prompt when not connected", async () => {
      connectionState.connections = [];
      renderPage();
      expect(
        await screen.findByText(/Connect your GitHub account/i),
      ).toBeInTheDocument();
      expect(
        screen.queryByPlaceholderText("Search repositories…"),
      ).not.toBeInTheDocument();
    });

    it("shows connect prompt when connection is null after load", async () => {
      connectionState.connections = [];
      renderPage();
      expect(
        await screen.findByText(/Connect your GitHub account/i),
      ).toBeInTheDocument();
    });

    it("configures GitHub or connects another account without leaving the create flow", async () => {
      const user = userEvent.setup();
      renderPage();

      await user.click(
        await screen.findByRole("button", { name: /Credentials \(1\)/ }),
      );

      expect(screen.getByText("acme-corp")).toBeInTheDocument();
      const configure = screen.getByRole("link", {
        name: "Configure in GitHub",
      });
      expect(configure).toHaveAttribute(
        "href",
        "https://github.com/settings/installations/42",
      );
      expect(configure).toHaveAttribute("target", "_blank");

      await user.click(
        screen.getByRole("button", { name: "Connect another account" }),
      );
      expect(connectGit).toHaveBeenCalledOnce();
    });
  });

  describe("form validation", () => {
    it("holds Deploy and says why once the chosen source is no longer valid", async () => {
      const user = userEvent.setup();
      renderPage();
      await user.click(
        await screen.findByRole("tab", { name: /Public Git URL/i }),
      );
      const url = screen.getByPlaceholderText(
        "https://github.com/you/your-repo",
      );
      await user.type(url, "https://github.com/acme-corp/web-frontend");
      await user.clear(screen.getByLabelText("Name"));
      await user.type(screen.getByLabelText("Name"), "web");
      const deploy = screen.getByRole("button", { name: /^Deploy / });
      expect(deploy).toBeEnabled();

      // The settings stay; the bar says why Deploy is held.
      await user.clear(url);
      expect(screen.getByLabelText("Name")).toHaveValue("web");
      expect(deploy).toBeDisabled();
      expect(deploy).toHaveAccessibleDescription(
        "Choose a source to continue.",
      );
    });

    it("refuses no name but an empty one (w6/465)", async () => {
      const user = userEvent.setup();
      renderPage();
      await user.click(
        await screen.findByRole("button", { name: /acme-corp\/web-frontend/ }),
      );
      const nameInput = screen.getByLabelText("Name");
      await user.clear(nameInput);
      await user.keyboard("{Enter}");
      expect(nameInput).toHaveAccessibleDescription(/Required/);
      expect(create).not.toHaveBeenCalled();
      await user.paste(" ");
      expect(nameInput).toHaveAttribute("aria-invalid", "false");
      const long = ` ${"x".repeat(101)}`;
      await user.paste(long.trim());
      expect(nameInput).toHaveAttribute("aria-invalid", "false");
      await user.keyboard("{Enter}");
      expect(create).toHaveBeenCalledWith(
        expect.objectContaining({ name: long }),
      );
    });

    // w5/m153: the name is a free-form label, as on Render; bex derives the
    // resource name from it and the form previews that derivation.
    it("accepts a name that is not a slug and previews its resource name", async () => {
      const user = userEvent.setup();
      renderPage();
      await user.click(
        await screen.findByRole("button", { name: /acme-corp\/web-frontend/ }),
      );
      expect(screen.queryByText(/^Resource name:/)).toBeNull();

      const nameInput = screen.getByLabelText("Name");
      await user.clear(nameInput);
      await user.type(nameInput, "My_API -invalid");
      expect(
        screen.getByText("Resource name: my-api-invalid"),
      ).toBeInTheDocument();
      expect(nameInput).not.toHaveAttribute("aria-invalid", "true");
      expect(screen.getByRole("button", { name: /^Deploy / })).toBeEnabled();
    });

    it("previews a long name's hashed resource name", async () => {
      const user = userEvent.setup();
      renderPage();
      await user.click(
        await screen.findByRole("button", { name: /acme-corp\/web-frontend/ }),
      );
      const typed = "Customer Billing Reconciliation Worker";
      const sum = createHash("sha256").update(typed).digest("hex").slice(0, 6);
      const nameInput = screen.getByLabelText("Name");
      await user.clear(nameInput);
      await user.type(nameInput, typed);
      expect(
        await screen.findByText(
          `Resource name: customer-billing-reconc-${sum}`,
        ),
      ).toBeInTheDocument();
    });

    it("enables Deploy when repo is selected and name is valid", async () => {
      const user = userEvent.setup();
      renderPage();
      await user.click(
        await screen.findByRole("button", { name: /acme-corp\/web-frontend/ }),
      );
      expect(screen.getByRole("button", { name: /^Deploy / })).toBeEnabled();
    });

    it("fills a cleared name from another repository", async () => {
      const REPO2: RepoView = {
        id: 1002,
        fullName: "acme-corp/api-service",
        private: true,
        defaultBranch: "main",
        htmlUrl: "https://github.com/acme-corp/api-service",
        cloneUrl: "https://github.com/acme-corp/api-service.git",
        accountLogin: "acme-corp",
      };
      reposState.repos = [REPO, REPO2];
      const user = userEvent.setup();
      renderPage();
      await user.click(
        await screen.findByRole("button", { name: /acme-corp\/web-frontend/ }),
      );
      const nameInput = screen.getByLabelText("Name");
      await user.clear(nameInput);
      // The picked repository folds into a summary row; Edit reopens the list.
      await user.click(screen.getByRole("button", { name: "Change source" }));
      await user.click(
        screen.getByRole("button", { name: /acme-corp\/api-service/ }),
      );
      expect(nameInput).toHaveValue("api-service");
    });
  });

  describe("name availability (w4/m19)", () => {
    it("shows 'Name is already in use' with a working suggestion that fills the name on accept", async () => {
      nameAvailabilityState.taken = true;
      nameAvailabilityState.suggestion = "web-1";
      const user = userEvent.setup();
      renderPage();
      await user.click(
        await screen.findByRole("button", { name: /acme-corp\/web-frontend/ }),
      );

      expect(screen.getByText("Name is already in use")).toBeInTheDocument();
      await user.click(screen.getByRole("button", { name: /^Deploy / }));
      expect(create).not.toHaveBeenCalled();
      expect(screen.getByLabelText("Name")).toHaveFocus();

      await user.click(screen.getByRole("button", { name: "Use web-1" }));
      expect(screen.getByLabelText("Name")).toHaveValue("web-1");

      // The mocked check is static (doesn't recompute per keystroke, unlike
      // the real debounced hook) — flip it to free and force one more render
      // to see accepting the suggestion actually clears the blocked state.
      nameAvailabilityState.taken = false;
      nameAvailabilityState.suggestion = null;
      await user.type(screen.getByLabelText("Name"), "!");
      await user.keyboard("{Backspace}");
      await user.click(screen.getByRole("button", { name: /^Deploy / }));
      expect(create).toHaveBeenCalledWith(
        expect.objectContaining({ name: "web-1" }),
      );
    });

    it("maps a raced create-mutation conflict to the same inline message", async () => {
      createServiceState.nameConflict = true;
      const user = userEvent.setup();
      renderPage();
      await user.click(
        await screen.findByRole("button", { name: /acme-corp\/web-frontend/ }),
      );
      expect(screen.getByText("Name is already in use")).toBeInTheDocument();
    });
  });

  // Render's create page answers spent Free instance hours with its own
  // form-level sentence, never the server's text or a toast (w4/m725).
  describe("spent Free instance hours", () => {
    afterEach(async () => {
      await act(() => i18n.changeLanguage("en"));
    });

    it("shows Render's sentence at the form root", async () => {
      createServiceState.freeHoursExhausted = true;
      const user = userEvent.setup();
      renderPage();
      await pickRepo(user);
      expect(screen.getByRole("alert")).toHaveTextContent(
        "You have reached your free instance usage limit for this month. Please select a paid compute plan to continue.",
      );
    });

    it.each(SUPPORTED_LANGUAGES.filter((language) => language !== "en"))(
      "words it in the dashboard's language (%s)",
      async (language) => {
        await act(() => switchLanguage(language));
        const sentence = i18n.t("services.freeInstanceHoursExhausted");
        expect(sentence).not.toMatch(/free instance usage limit/);
        createServiceState.freeHoursExhausted = true;
        const user = userEvent.setup();
        renderPage();
        await pickRepo(user);
        expect(screen.getByRole("alert")).toHaveTextContent(sentence);
      },
    );

    it("shows nothing for another refusal", async () => {
      const user = userEvent.setup();
      renderPage();
      await pickRepo(user);
      expect(screen.queryByRole("alert")).toBeNull();
    });
  });

  describe("plan picker", () => {
    it("renders a row per catalog tier, defaulting to the first", async () => {
      const user = userEvent.setup();
      renderPage();
      await pickRepo(user);
      const plans = within(
        screen.getByRole("radiogroup", { name: "Compute Plan" }),
      );
      expect(plans.getByText("Free")).toBeInTheDocument();
      expect(plans.getByText("Starter")).toBeInTheDocument();
      expect(plans.getByText("$0.00/month")).toBeInTheDocument();
      expect(plans.getByText("$4.90/month")).toBeInTheDocument();
      expect(screen.getByRole("radio", { name: /Free/i })).toHaveAttribute(
        "aria-checked",
        "true",
      );
    });

    it("offers no Free tier for a background worker and defaults to the first paid tier (w6/025)", async () => {
      const user = userEvent.setup();
      const { router } = renderPage();
      await pickRepo(user);
      await chooseType(router, "background_worker");
      expect(screen.queryByText("Free")).not.toBeInTheDocument();
      expect(screen.getByRole("radio", { name: /Starter/i })).toHaveAttribute(
        "aria-checked",
        "true",
      );
    });
  });

  describe("create flow", () => {
    it("sends the name as typed, for bex-api to derive the resource name (w6/465)", async () => {
      const user = userEvent.setup();
      renderPage();
      await user.click(
        await screen.findByRole("button", { name: /acme-corp\/web-frontend/ }),
      );
      const nameInput = screen.getByLabelText("Name");
      await user.clear(nameInput);
      await user.type(nameInput, " My API ");
      expect(screen.getByText("Resource name: my-api")).toBeInTheDocument();
      await user.click(screen.getByRole("button", { name: /^Deploy / }));
      expect(create).toHaveBeenCalledWith(
        expect.objectContaining({ name: " My API " }),
      );
    });

    it("preselects Project and Environment from validated URL context", async () => {
      const user = userEvent.setup();
      renderPage("/?projectId=prj-platform&environmentId=env-production");
      await pickRepo(user);

      expect(
        await screen.findByRole("combobox", { name: "Project" }),
      ).toHaveTextContent("Platform");
      expect(
        screen.getByRole("combobox", { name: "Environment" }),
      ).toHaveTextContent("Production");
      await user.click(screen.getByRole("button", { name: /^Deploy / }));
      expect(create).toHaveBeenCalledWith(
        expect.objectContaining({ environmentId: "env-production" }),
      );
    });

    // w4/m221 (a856): a failed Environments read once cleared the contextual
    // Environment, and Deploy then created an unassigned service.
    it("keeps the contextual Environment in the create request when its list fails to load", async () => {
      const saved = environmentsState.environments;
      environmentsState.environments = [];
      environmentsState.error = new Error("lookup failed");
      onTestFinished(() => {
        environmentsState.environments = saved;
        environmentsState.error = undefined;
      });
      const user = userEvent.setup();
      renderPage("/?projectId=prj-platform&environmentId=env-production");
      await pickRepo(user);

      expect(await screen.findByRole("alert")).toHaveTextContent(
        /couldn't load projects or environments/i,
      );
      expect(
        screen.getByRole("combobox", { name: "Environment" }),
      ).not.toHaveTextContent("No environment");
      await user.click(screen.getByRole("button", { name: /^Deploy / }));
      expect(create).toHaveBeenCalledWith(
        expect.objectContaining({ environmentId: "env-production" }),
      );
    });

    it("clears stale Project and Environment URL context", async () => {
      const user = userEvent.setup();
      renderPage("/?projectId=prj-stale&environmentId=env-production");
      await pickRepo(user);

      expect(
        await screen.findByRole("combobox", { name: "Project" }),
      ).toHaveTextContent("No project");
      expect(
        screen.getByRole("combobox", { name: "Environment" }),
      ).toBeDisabled();
    });

    it("calls create with repo and selected plan, then resolves", async () => {
      const user = userEvent.setup();
      renderPage();
      await user.click(
        await screen.findByRole("button", { name: /acme-corp\/web-frontend/ }),
      );
      await user.click(screen.getByRole("radio", { name: /Starter/i }));
      await user.click(screen.getByRole("button", { name: /^Deploy / }));
      expect(create).toHaveBeenCalledWith(
        expect.objectContaining({
          name: "web-frontend",
          repo: "https://github.com/acme-corp/web-frontend.git",
          plan: "starter",
          autoDeploy: true,
          runtime: "node",
          buildCommand: "npm install",
          startCommand: "npm start",
        }),
      );
    });

    it("submits a paid plan for a background worker even after Free was picked under another type (w6/025)", async () => {
      const user = userEvent.setup();
      const { router } = renderPage();
      await user.click(
        await screen.findByRole("button", { name: /acme-corp\/web-frontend/ }),
      );
      await user.click(screen.getByRole("radio", { name: /Free/i }));
      await chooseType(router, "background_worker");
      await user.click(screen.getByRole("button", { name: /^Deploy / }));
      expect(create).toHaveBeenCalledWith(
        expect.objectContaining({
          type: "background_worker",
          plan: "starter",
        }),
      );
    });

    it("submits the selected Render runtime and commands", async () => {
      const user = userEvent.setup();
      renderPage();
      await user.click(
        await screen.findByRole("button", { name: /acme-corp\/web-frontend/ }),
      );
      await user.click(screen.getByRole("combobox", { name: /Runtime/i }));
      await user.click(screen.getByRole("option", { name: "Python 3" }));
      await user.click(screen.getByRole("button", { name: /^Deploy / }));
      expect(create).toHaveBeenCalledWith(
        expect.objectContaining({
          runtime: "python",
          buildCommand: "pip install -r requirements.txt",
          startCommand: "gunicorn app:app",
        }),
      );
    });

    it("shows Docker-only fields and submits Dockerfile Path plus Docker Command", async () => {
      const user = userEvent.setup();
      renderPage();
      await user.click(
        await screen.findByRole("button", { name: /acme-corp\/web-frontend/ }),
      );
      await user.click(screen.getByRole("combobox", { name: /Runtime/i }));
      await user.click(screen.getByRole("option", { name: "Docker" }));
      // Render keeps a Dockerfile service's Docker settings under Advanced.
      expect(
        screen.queryByLabelText("Dockerfile Path"),
      ).not.toBeInTheDocument();
      await openAdvanced(user);

      expect(screen.getByLabelText("Dockerfile Path")).toBeInTheDocument();
      expect(screen.getByLabelText("Docker Command")).toBeInTheDocument();
      expect(screen.getByLabelText("Registry Credential")).toBeInTheDocument();
      expect(screen.queryByLabelText("Build Command")).not.toBeInTheDocument();
      await user.type(
        screen.getByLabelText("Dockerfile Path"),
        "docker/Dockerfile.prod",
      );
      await user.type(screen.getByLabelText("Docker Command"), "bin/server");
      await user.click(screen.getByRole("button", { name: /^Deploy / }));

      expect(create).toHaveBeenCalledWith(
        expect.objectContaining({
          runtime: "docker",
          dockerfilePath: "docker/Dockerfile.prod",
          startCommand: "bin/server",
        }),
      );
    });

    it("submits the selected registry credential for a private Dockerfile base image", async () => {
      const user = userEvent.setup();
      renderPage();
      await user.click(
        await screen.findByRole("button", { name: /acme-corp\/web-frontend/ }),
      );
      await user.click(screen.getByRole("combobox", { name: /Runtime/i }));
      await user.click(screen.getByRole("option", { name: "Docker" }));
      await openAdvanced(user);
      await user.click(
        screen.getByRole("combobox", { name: /Registry credential/i }),
      );
      await user.click(
        screen.getByRole("option", { name: /Private GHCR \(ghcr.io\)/i }),
      );
      await user.click(screen.getByRole("button", { name: /^Deploy / }));

      expect(create).toHaveBeenCalledWith(
        expect.objectContaining({
          repo: "https://github.com/acme-corp/web-frontend.git",
          runtime: "docker",
          registryCredentialId: "rgc-private",
        }),
      );
    });

    it("submits create-time secret files and environment assignment", async () => {
      const user = userEvent.setup();
      renderPage();
      await user.click(
        await screen.findByRole("button", { name: /acme-corp\/web-frontend/ }),
      );
      await user.click(screen.getByRole("combobox", { name: "Project" }));
      await user.click(screen.getByRole("option", { name: "Platform" }));
      await user.click(screen.getByRole("combobox", { name: "Environment" }));
      await user.click(screen.getByRole("option", { name: "Production" }));
      await openAdvanced(user);
      await user.click(screen.getByRole("button", { name: "Add Secret File" }));
      await user.type(
        screen.getByRole("textbox", { name: "File name for secret file 1" }),
        "credentials.json",
      );
      await user.type(
        screen.getByRole("textbox", { name: "Secret file 1 contents" }),
        "secret-content",
      );
      await user.click(screen.getByRole("button", { name: /^Deploy / }));

      expect(create).toHaveBeenCalledWith(
        expect.objectContaining({
          environmentId: "env-production",
          secretFiles: [
            { name: "credentials.json", content: "secret-content" },
          ],
        }),
      );
    });

    it("clears a stale Dockerfile Path when switching back to a native runtime", async () => {
      const user = userEvent.setup();
      renderPage();
      await user.click(
        await screen.findByRole("button", { name: /acme-corp\/web-frontend/ }),
      );
      const runtime = screen.getByRole("combobox", { name: /Runtime/i });
      await user.click(runtime);
      await user.click(screen.getByRole("option", { name: "Docker" }));
      await openAdvanced(user);
      await user.type(
        screen.getByLabelText("Dockerfile Path"),
        "docker/Dockerfile.stale",
      );

      await user.click(runtime);
      await user.click(screen.getByRole("option", { name: "Node" }));
      expect(
        screen.queryByLabelText("Dockerfile Path"),
      ).not.toBeInTheDocument();
      await user.click(screen.getByRole("button", { name: /^Deploy / }));

      expect(create).toHaveBeenCalledWith(
        expect.objectContaining({ runtime: "node", dockerfilePath: undefined }),
      );
    });
    it("shows the image field but no branch/autoDeploy when on Existing Image tab", async () => {
      const user = userEvent.setup();
      renderPage();
      await user.click(
        await screen.findByRole("tab", { name: /Existing Image/i }),
      );
      expect(screen.queryByLabelText("Branch")).not.toBeInTheDocument();
      expect(screen.queryByLabelText(/Auto-deploy/i)).not.toBeInTheDocument();
      expect(
        screen.getByPlaceholderText("docker.io/library/nginx:latest"),
      ).toBeInTheDocument();
    });

    it("links to credential settings when the workspace has no stored credentials", async () => {
      registryCredentialsState.credentials = [];
      const user = userEvent.setup();
      renderPage();
      await user.click(
        await screen.findByRole("tab", { name: /Existing Image/i }),
      );

      expect(
        screen.getByText("No stored registry credentials are available."),
      ).toBeInTheDocument();
      expect(
        screen.getByRole("link", { name: "Manage registry credentials" }),
      ).toHaveAttribute("href", "/workspace/settings#registry-credentials");
    });

    it("keeps the credential selector hidden for a native Git source", async () => {
      const user = userEvent.setup();
      renderPage();
      await user.click(
        await screen.findByRole("button", { name: /acme-corp\/web-frontend/ }),
      );

      expect(
        screen.queryByRole("combobox", { name: /Registry credential/i }),
      ).not.toBeInTheDocument();
    });

    it("submits the selected registry credential with an existing image", async () => {
      const user = userEvent.setup();
      renderPage();
      await user.click(
        await screen.findByRole("tab", { name: /Existing Image/i }),
      );
      await user.type(
        screen.getByPlaceholderText("docker.io/library/nginx:latest"),
        "ghcr.io/acme/private-web:latest",
      );
      // A valid image reveals the settings, Name among them.
      await user.type(screen.getByLabelText("Name"), "private-web");
      await user.click(
        screen.getByRole("combobox", { name: /Registry credential/i }),
      );
      await user.click(
        screen.getByRole("option", { name: /Private GHCR \(ghcr.io\)/i }),
      );
      await user.click(screen.getByRole("button", { name: /^Deploy / }));

      expect(create).toHaveBeenCalledWith(
        expect.objectContaining({
          image: "ghcr.io/acme/private-web:latest",
          registryCredentialId: "rgc-private",
        }),
      );
    });

    // w4/735: as on Render, the image's registry narrows the dropdown, and an
    // image on a host Render cannot name lists every credential.
    it("lists only the credentials for the image's registry", async () => {
      registryCredentialsState.credentials = [
        PRIVATE_REGISTRY_CREDENTIAL,
        {
          ...PRIVATE_REGISTRY_CREDENTIAL,
          id: "rgc-hub",
          name: "Hub",
          registry: "DOCKER",
          host: "docker.io",
        },
      ];
      const user = userEvent.setup();
      renderPage();
      await user.click(
        await screen.findByRole("tab", { name: /Existing Image/i }),
      );
      const field = screen.getByPlaceholderText(
        "docker.io/library/nginx:latest",
      );
      const options = async () => {
        await user.click(
          screen.getByRole("combobox", { name: /Registry credential/i }),
        );
        const names = screen
          .getAllByRole("option")
          .map((option) => option.textContent?.trim());
        await user.keyboard("{Escape}");
        return names;
      };

      await user.type(field, "ghcr.io/acme/private-web:1");
      expect(await options()).toEqual([
        "Add credential",
        "No credential — public image",
        "Private GHCR (ghcr.io)",
      ]);

      await user.clear(field);
      await user.type(field, "registry.example.com/private-web:1");
      expect(await options()).toEqual([
        "Add credential",
        "No credential — public image",
        "Private GHCR (ghcr.io)",
        "Hub (docker.io)",
      ]);
    });

    // w4/m670: Render's Credential dropdown starts with Add credential, which
    // adds one over the half-filled form and selects it.
    it("adds a credential from the dropdown and selects it, leaving the form as typed", async () => {
      const user = userEvent.setup();
      renderPage();
      await user.click(
        await screen.findByRole("tab", { name: /Existing Image/i }),
      );
      await user.type(
        screen.getByPlaceholderText("docker.io/library/nginx:latest"),
        "ghcr.io/acme/private-web:latest",
      );
      await user.clear(screen.getByLabelText("Name"));
      await user.type(screen.getByLabelText("Name"), "web-private");
      await user.click(screen.getByRole("radio", { name: /Starter/i }));

      await user.click(
        screen.getByRole("combobox", { name: /Registry credential/i }),
      );
      const options = screen.getAllByRole("option");
      expect(options[0]).toHaveTextContent("Add credential");
      await user.click(options[0]);
      const dialog = await screen.findByRole("dialog");
      await user.type(within(dialog).getByLabelText("Name"), "Added GHCR");
      await user.click(
        within(dialog).getByRole("combobox", { name: "Registry" }),
      );
      await user.click(await screen.findByRole("option", { name: "GitHub" }));
      await user.type(within(dialog).getByLabelText("Username"), "robot");
      await user.type(
        within(dialog).getByLabelText("Personal Access Token"),
        "ghp_token",
      );
      await user.click(
        within(dialog).getByRole("button", { name: "Add Credential" }),
      );

      expect(createRegistryCredential).toHaveBeenCalledWith(
        expect.objectContaining({ registry: "GITHUB", name: "Added GHCR" }),
      );
      expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
      expect(
        screen.getByRole("combobox", { name: /Registry credential/i }),
      ).toHaveTextContent("Added GHCR (ghcr.io)");
      // Nothing else in the form moved.
      expect(
        screen.getByPlaceholderText("docker.io/library/nginx:latest"),
      ).toHaveValue("ghcr.io/acme/private-web:latest");
      expect(screen.getByLabelText("Name")).toHaveValue("web-private");
      expect(screen.getByRole("radio", { name: /Starter/i })).toBeChecked();

      await user.click(screen.getByRole("button", { name: /^Deploy / }));
      expect(create).toHaveBeenCalledWith(
        expect.objectContaining({
          name: "web-private",
          plan: "starter",
          image: "ghcr.io/acme/private-web:latest",
          registryCredentialId: "rgc-added",
        }),
      );
    });

    // w1/m673: Render's create form connects an image only once its check
    // says it is deployable; the bar says why Deploy waits.
    it("holds Deploy while the image is checked and after it fails, then deploys once its credential reads it", async () => {
      const user = userEvent.setup();
      renderPage();
      await user.click(
        await screen.findByRole("tab", { name: /Existing Image/i }),
      );
      const field = screen.getByPlaceholderText(
        "docker.io/library/nginx:latest",
      );
      await user.type(field, "ghcr.io/acme/slow-web:latest");
      await user.type(screen.getByLabelText("Name"), "private-web");
      const deploy = screen.getByRole("button", { name: /^Deploy / });
      expect(deploy).toBeDisabled();
      expect(deploy).toHaveAccessibleDescription("Checking the image…");

      await user.clear(field);
      await user.type(field, "ghcr.io/acme/private-web:latest");
      expect(deploy).toBeDisabled();
      expect(deploy).toHaveAccessibleDescription(
        "This image can't be deployed. Check the image URL and credential.",
      );
      expect(screen.getByRole("alert")).toHaveTextContent(
        /No public image found/,
      );
      await user.click(deploy);
      expect(create).not.toHaveBeenCalled();

      await user.click(
        screen.getByRole("combobox", { name: /Registry credential/i }),
      );
      await user.click(
        screen.getByRole("option", { name: /Private GHCR \(ghcr.io\)/i }),
      );
      expect(deploy).toBeEnabled();
      await user.click(deploy);
      expect(create).toHaveBeenCalledWith(
        expect.objectContaining({
          image: "ghcr.io/acme/private-web:latest",
          registryCredentialId: "rgc-private",
        }),
      );
    }, 60_000);

    // w1/184: the image is checked again on every edit, and at 390 px the
    // checking reason wraps onto a line of its own, so the bar keeps that
    // line once a check passes and Deploy does not move.
    it("keeps the checking reason's line in the bar once the image passes", async () => {
      const user = userEvent.setup();
      renderPage();
      await user.click(
        await screen.findByRole("tab", { name: /Existing Image/i }),
      );
      const field = screen.getByPlaceholderText(
        "docker.io/library/nginx:latest",
      );
      await user.type(field, "ghcr.io/acme/slow-web:latest");
      await user.type(screen.getByLabelText("Name"), "image-web");
      const deploy = screen.getByRole("button", { name: /^Deploy / });
      expect(deploy).toHaveAccessibleDescription("Checking the image…");
      const checking = screen.getByText("Checking the image…");
      expect(checking).not.toHaveAttribute("aria-hidden");
      const row = checking.parentElement;

      await user.clear(field);
      await user.type(field, "docker.io/library/nginx:latest");
      expect(deploy).toBeEnabled();
      expect(deploy).not.toHaveAccessibleDescription();
      const reserved = screen.getByText("Checking the image…");
      expect(reserved).toHaveAttribute("aria-hidden", "true");
      expect(reserved).toHaveClass("invisible");
      // In the reason's own place, after the price.
      expect(reserved.parentElement).toBe(row);
      expect(row!.lastElementChild).toBe(reserved);
    });

    it("submits an explicit no-credential choice for a public image", async () => {
      const user = userEvent.setup();
      renderPage();
      await user.click(
        await screen.findByRole("tab", { name: /Existing Image/i }),
      );
      await user.type(
        screen.getByPlaceholderText("docker.io/library/nginx:latest"),
        "docker.io/library/nginx:latest",
      );
      await user.type(screen.getByLabelText("Name"), "public-web");
      await user.click(screen.getByRole("button", { name: /^Deploy / }));

      expect(create).toHaveBeenCalledWith(
        expect.objectContaining({
          image: "docker.io/library/nginx:latest",
          registryCredentialId: "",
        }),
      );
    });
  });

  // The type is the page's heading, switched from the breadcrumb ("New Web
  // Service ▾") through ?type= — Render's create pages carry no in-page type
  // cards (live capture 2026-11-21).
  describe("service type from ?type=", () => {
    it("opens on the Source Code row alone; the settings and Deploy wait for a source", async () => {
      const user = userEvent.setup();
      renderPage();
      expect(
        await screen.findByRole("heading", {
          level: 1,
          name: "New Web Service",
        }),
      ).toBeInTheDocument();
      expect(screen.getByText("Source Code")).toBeInTheDocument();
      expect(screen.queryByRole("radio")).not.toBeInTheDocument();
      expect(screen.queryByLabelText("Name")).not.toBeInTheDocument();
      expect(
        screen.queryByRole("button", { name: /^Deploy / }),
      ).not.toBeInTheDocument();

      await pickRepo(user);
      // The pick folds into a summary row and the settings open below it.
      expect(
        screen.queryByPlaceholderText("Search repositories…"),
      ).not.toBeInTheDocument();
      expect(screen.getByLabelText("Name")).toHaveValue("web-frontend");
      expect(
        screen.getByRole("button", { name: "Deploy web service" }),
      ).toBeEnabled();
    });

    it("names the submit for the type it deploys", async () => {
      const user = userEvent.setup();
      const { router } = renderPage();
      await pickRepo(user);
      for (const [type, label] of [
        ["web_service", "Deploy web service"],
        ["private_service", "Deploy private service"],
        ["background_worker", "Deploy background worker"],
        ["cron_job", "Deploy cron job"],
        ["static_site", "Deploy static site"],
      ] as const) {
        await chooseType(router, type);
        expect(screen.getByRole("button", { name: label })).toBeInTheDocument();
      }
    });

    // w4/546: a cron job is billed per second only while a run executes, so
    // its plan rows price a minute of run time; a web service keeps its
    // monthly price.
    it("prices a cron job's plans per minute of run time", async () => {
      instanceTypesState.instanceTypes = [
        FREE,
        { ...STARTER, usdPerMinute: "0.00011" },
      ];
      const user = userEvent.setup();
      renderPage("/?type=cron_job");
      await pickRepo(user);
      const plans = within(
        screen.getByRole("radiogroup", { name: "Compute Plan" }),
      );
      expect(plans.getByText("$0.00011/min")).toBeInTheDocument();
      expect(
        screen.getByText(
          "A cron job is billed per second while a run executes. The minimum charge is $0.70 a month per cron job.",
        ),
      ).toBeInTheDocument();
      expect(screen.queryByText("$4.90/month")).not.toBeInTheDocument();
    });

    it("keeps a web service's monthly plan price", async () => {
      instanceTypesState.instanceTypes = [
        FREE,
        { ...STARTER, usdPerMinute: "0.00011" },
      ];
      const user = userEvent.setup();
      renderPage("/?type=web_service");
      await pickRepo(user);
      const plans = within(
        screen.getByRole("radiogroup", { name: "Compute Plan" }),
      );
      expect(plans.getByText("$4.90/month")).toBeInTheDocument();
      expect(screen.queryByText(/\/min/)).not.toBeInTheDocument();
    });

    it("preselects the type from ?type= (Render /cron/new deep link)", async () => {
      const user = userEvent.setup();
      renderPage("/?type=cron_job");
      expect(
        await screen.findByRole("heading", { level: 1, name: "New Cron Job" }),
      ).toBeInTheDocument();
      await pickRepo(user);
      // the cron-only Schedule field is shown with no type switch needed
      expect(screen.getByLabelText("Schedule")).toBeInTheDocument();
    });

    // w4/182: a mistyped or legacy ?type= opens the plain web wizard — the Web
    // heading and its Free plan — never a typeless hybrid.
    it.each(["worker", "bogus123"])(
      "opens the default web wizard for an unknown ?type=%s",
      async (type) => {
        const user = userEvent.setup();
        renderPage(`/?type=${type}`);
        expect(
          await screen.findByRole("heading", {
            level: 1,
            name: "New Web Service",
          }),
        ).toBeInTheDocument();
        await pickRepo(user);
        expect(
          screen.getByRole("radio", { name: /Free/i }),
        ).toBeInTheDocument();
      },
    );

    // w5/078: see parseNewServiceSearch.
    it("hands readers no rejected ?type= or empty id", async () => {
      const { router } = renderPage("/?type=bogus123&projectId=");
      await screen.findByRole("tab", { name: /GitHub/i });
      expect(router.state.matches.at(-1)?.search).toMatchObject({
        type: undefined,
        projectId: undefined,
      });
    });

    it("shows cron-specific chrome and a pre-filled schedule on the cron deep link", async () => {
      const user = userEvent.setup();
      renderPage("/?type=cron_job");
      // Heading + subtitle read as a cron form, not the generic New Service.
      expect(
        await screen.findByRole("heading", { level: 1, name: "New Cron Job" }),
      ).toBeInTheDocument();
      expect(
        screen.getByText("Run a command on a recurring schedule."),
      ).toBeInTheDocument();
      await pickRepo(user);
      // Schedule is pre-filled with a valid default (Render parity).
      expect(screen.getByLabelText("Schedule")).toHaveValue("*/5 * * * *");
    });

    it("preselects static site from ?type=static_site", async () => {
      renderPage("/?type=static_site");
      expect(
        await screen.findByRole("heading", {
          level: 1,
          name: "New Static Site",
        }),
      ).toBeInTheDocument();
    });
  });

  // w6/m43 t003: the heading/subtitle used to branch only on cron, so the
  // other four types all read "New Service / Deploy a web service …" — the
  // page contradicting the type its own picker showed as selected.
  describe("per-type page heading and subtitle", () => {
    const CASES: {
      type: ServiceType;
      heading: string;
      subtitle: string;
    }[] = [
      {
        type: "web_service",
        heading: "New Web Service",
        subtitle: "Deploy a web service from a Git repo or Docker image.",
      },
      {
        type: "private_service",
        heading: "New Private Service",
        subtitle: "Deploy a private service from a Git repo or Docker image.",
      },
      {
        type: "background_worker",
        heading: "New Background Worker",
        subtitle: "Deploy a background worker from a Git repo or Docker image.",
      },
      {
        type: "cron_job",
        heading: "New Cron Job",
        subtitle: "Run a command on a recurring schedule.",
      },
      {
        type: "static_site",
        heading: "New Static Site",
        subtitle: "Build and deploy a static site from a Git repo.",
      },
    ];

    for (const { type, heading, subtitle } of CASES) {
      it(`names the type in the heading and subtitle: ${heading}`, async () => {
        const { router } = renderPage();
        await screen.findByRole("tab", { name: /GitHub/i });
        await chooseType(router, type);
        expect(
          screen.getByRole("heading", { level: 1, name: heading }),
        ).toBeInTheDocument();
        expect(screen.getByText(subtitle)).toBeInTheDocument();
      });
    }

    it("never describes a non-web type as a web service", async () => {
      const user = userEvent.setup();
      const { router } = renderPage();
      await pickRepo(user);
      await chooseType(router, "background_worker");
      expect(
        screen.queryByText(
          "Deploy a web service from a Git repo or Docker image.",
        ),
      ).not.toBeInTheDocument();
      expect(
        screen.queryByRole("heading", { level: 1, name: "New Service" }),
      ).not.toBeInTheDocument();
    });
  });

  // w6/045: w6/m43 made the tab title and <h1> agree on initial load, but
  // clicking a Service Type radio only updated in-memory state — head() reads
  // match.search.type, so document.title stayed frozen at the load-time type.
  // The radio's onChange now mirrors the choice into ?type= (replace: true).
  describe("tab title follows the Service Type radio", () => {
    it("updates ?type=, the tab title, and the heading together on a radio click", async () => {
      const { router } = renderPageWithHead();
      await screen.findByRole("tab", { name: /GitHub/i });
      await waitFor(() =>
        expect(document.title).toBe("New Web Service ・ bex Dashboard"),
      );

      await chooseType(router, "private_service");

      expect(
        screen.getByRole("heading", { level: 1, name: "New Private Service" }),
      ).toBeInTheDocument();
      await waitFor(() =>
        expect(router.state.location.search).toMatchObject({
          type: "private_service",
        }),
      );
      await waitFor(() =>
        expect(document.title).toBe("New Private Service ・ bex Dashboard"),
      );
    });

    it("replaces history and keeps other search params on a type switch", async () => {
      const { router } = renderPageWithHead(
        "/?projectId=prj-platform&environmentId=env-production",
      );
      await screen.findByRole("tab", { name: /GitHub/i });

      await chooseType(router, "cron_job");

      await waitFor(() =>
        expect(router.state.location.search).toMatchObject({
          type: "cron_job",
          projectId: "prj-platform",
          environmentId: "env-production",
        }),
      );
      // replace: true — no extra history entry for the same form page.
      expect(router.history.length).toBe(1);
    });

    it("keeps in-progress form state across a type switch (no remount)", async () => {
      const user = userEvent.setup();
      const { router } = renderPageWithHead();
      await user.click(
        await screen.findByRole("button", { name: /acme-corp\/web-frontend/ }),
      );
      expect(screen.getByLabelText("Name")).toHaveValue("web-frontend");

      await chooseType(router, "background_worker");

      await waitFor(() =>
        expect(router.state.location.search).toMatchObject({
          type: "background_worker",
        }),
      );
      // The selected repo and derived name survive the search-param update.
      expect(screen.getByLabelText("Name")).toHaveValue("web-frontend");
      expect(
        screen.getByRole("heading", {
          level: 1,
          name: "New Background Worker",
        }),
      ).toBeInTheDocument();
      expect(
        screen.getByRole("button", { name: "Deploy background worker" }),
      ).toBeInTheDocument();
    });
  });

  // w1/m1128: Render's create form has no port field, and its Existing Image
  // tab says nothing about a port: the image's declared port, PORT or the one
  // bex detects serves it. No type gets a port row or a $PORT hint.
  describe("Existing Image port copy", () => {
    async function enterImage(type: ServiceType) {
      const user = userEvent.setup();
      const { router } = renderPage();
      await screen.findByRole("tab", { name: /GitHub/i });
      await chooseType(router, type);
      await user.click(screen.getByRole("tab", { name: /Existing Image/i }));
      await user.type(
        screen.getByPlaceholderText("docker.io/library/nginx:latest"),
        "docker.io/library/nginx:latest",
      );
    }

    it.each([
      "web_service",
      "private_service",
      "background_worker",
      "cron_job",
    ] as const)("says nothing about a port for a %s", async (type) => {
      await enterImage(type);
      expect(screen.queryByLabelText(/^Port/)).not.toBeInTheDocument();
      expect(
        screen.queryByText(/the port the image declares/i),
      ).not.toBeInTheDocument();
      expect(screen.queryByText(/\$PORT/)).not.toBeInTheDocument();
    });
  });

  // w1/m1128: Render's create form has no port field. A service serves on
  // PORT (10000 unless set in the form's environment), its image's declared
  // port or the one bex detects, so the form asks for none and sends none.
  describe("service port", () => {
    it.each([
      "web_service",
      "private_service",
      "background_worker",
      "cron_job",
      "static_site",
    ] as const)("renders no port field for a %s", async (type) => {
      const user = userEvent.setup();
      const { router } = renderPage();
      await pickRepo(user);
      await chooseType(router, type);

      expect(screen.queryByLabelText(/^Port/)).not.toBeInTheDocument();
      expect(
        screen.queryByText(/container must listen on port/i),
      ).not.toBeInTheDocument();
    });

    it("creates a web service without a port", async () => {
      const user = userEvent.setup();
      renderPage();
      await user.click(
        await screen.findByRole("button", { name: /acme-corp\/web-frontend/ }),
      );
      await user.click(screen.getByRole("button", { name: /^Deploy / }));

      expect(create).toHaveBeenCalledTimes(1);
      expect(create.mock.calls[0][0]).not.toHaveProperty("port");
    });

    // w5/m149: Render lets a service set PORT, so the wizard accepts it.
    it("accepts a PORT env var like any other key", async () => {
      const user = userEvent.setup();
      renderPage();
      await pickRepo(user);
      await user.type(
        screen.getAllByLabelText(/^Variable \d+ key$/)[0],
        "PORT",
      );

      expect(screen.getAllByLabelText(/^Variable \d+ key$/)[0]).toHaveAttribute(
        "aria-invalid",
        "false",
      );
      expect(
        screen.queryByText(/port field|valid environment variable/i),
      ).not.toBeInTheDocument();
    });

    // w4/776: Render's create form refuses a variable row with no key beside
    // other rows once it is submitted, and a lone empty row is left out.
    it("refuses a blank variable row beside others with Required on Deploy, then deploys once it is gone", async () => {
      const user = userEvent.setup();
      renderPage();
      await pickRepo(user);
      await user.type(screen.getByLabelText("Variable 1 key"), "A");
      await user.type(screen.getByLabelText("Variable 1 value"), "1");
      await user.click(screen.getByRole("button", { name: "Add Variable" }));
      const blank = screen.getByLabelText("Variable 2 key");
      // Nothing is marked before a submit, as on Render.
      expect(blank).toHaveAttribute("aria-invalid", "false");
      const deploy = screen.getByRole("button", { name: /^Deploy / });
      expect(deploy).toBeEnabled();

      await user.click(deploy);
      expect(create).not.toHaveBeenCalled();
      expect(blank).toHaveAttribute("aria-invalid", "true");
      expect(blank).toHaveAccessibleDescription("Required");
      expect(blank).toHaveFocus();

      await user.click(
        screen.getByRole("button", { name: "Remove variable 2" }),
      );
      expect(screen.getByLabelText("Variable 1 key")).toHaveAttribute(
        "aria-invalid",
        "false",
      );
      await user.click(deploy);
      expect(create).toHaveBeenCalledWith(
        expect.objectContaining({ envVars: [{ key: "A", value: "1" }] }),
      );
    });

    it("leaves a lone empty variable row out of the create without a word", async () => {
      const user = userEvent.setup();
      renderPage();
      await pickRepo(user);
      await user.click(screen.getByRole("button", { name: /^Deploy / }));
      expect(create).toHaveBeenCalled();
      expect(create.mock.calls[0][0].envVars ?? []).toEqual([]);
    });
  });

  describe("per-type conditional fields", () => {
    it("shows schedule and Render's Command field with help and $ prefix for a native cron job", async () => {
      const user = userEvent.setup();
      const { router } = renderPage();
      await pickRepo(user);
      await chooseType(router, "cron_job");
      const schedule = screen.getByLabelText("Schedule");
      expect(schedule).toBeInTheDocument();
      expect(schedule).toHaveAttribute("placeholder", "*/5 * * * *");
      expect(
        screen.getByRole("link", { name: "cron expression." }),
      ).toHaveAttribute(
        "href",
        "https://en.wikipedia.org/wiki/Cron#Cron_expression",
      );
      expect(screen.getByLabelText("Command")).toBeInTheDocument();
      expect(screen.queryByLabelText("Start Command")).not.toBeInTheDocument();
      expect(
        screen.getByText("The command to run periodically."),
      ).toBeInTheDocument();
      expect(screen.getByText("$")).toBeInTheDocument();

      await user.type(screen.getByLabelText("Root Directory"), "apps/cron");
      expect(screen.getByText("apps/cron/ $")).toBeInTheDocument();
    });

    it("hides main Command and shows Docker Command only under Advanced for Docker and Existing Image crons (w35/m935)", async () => {
      const user = userEvent.setup();
      renderPage("/?type=cron_job");
      await pickRepo(user);
      // Native cron shows main Command and no Docker Command under Advanced.
      expect(screen.getByLabelText("Command")).toBeInTheDocument();
      await user.type(screen.getByLabelText("Command"), "node native-draft.js");

      // Switch to Docker runtime: main Command disappears, Advanced gains Docker Command.
      await user.click(screen.getByRole("combobox", { name: /Runtime/i }));
      await user.click(screen.getByRole("option", { name: "Docker" }));
      expect(screen.queryByLabelText("Command")).not.toBeInTheDocument();
      expect(screen.queryByLabelText("Docker Command")).not.toBeInTheDocument();

      await openAdvanced(user);
      const dockerCmd = screen.getByLabelText("Docker Command");
      expect(dockerCmd).toHaveValue("");
      await user.type(dockerCmd, "./cron-docker.sh");
      await user.click(screen.getByRole("button", { name: /^Deploy / }));
      expect(create).toHaveBeenCalledWith(
        expect.objectContaining({
          type: "cron_job",
          runtime: "docker",
          dockerCommand: "./cron-docker.sh",
        }),
      );
      const dockerPayload = create.mock.calls.at(-1)?.[0] as Record<
        string,
        unknown
      >;
      expect(dockerPayload.command).toBeUndefined();
      expect(dockerPayload.startCommand).toBeUndefined();
    });

    it("shows Docker Command only under Advanced for an Existing Image cron and submits dockerCommand (w35/m935)", async () => {
      const user = userEvent.setup();
      renderPage("/?type=cron_job");
      await user.click(
        await screen.findByRole("tab", { name: /Existing Image/i }),
      );
      await user.type(
        screen.getByPlaceholderText("docker.io/library/nginx:latest"),
        "docker.io/library/busybox:1.37",
      );
      expect(screen.queryByLabelText("Command")).not.toBeInTheDocument();
      expect(screen.queryByLabelText("Docker Command")).not.toBeInTheDocument();

      await openAdvanced(user);
      const imageCmd = screen.getByLabelText("Docker Command");
      expect(imageCmd).toHaveValue("");
      await user.type(imageCmd, "echo tick");
      await user.click(screen.getByRole("button", { name: /^Deploy / }));
      expect(create).toHaveBeenCalledWith(
        expect.objectContaining({
          type: "cron_job",
          runtime: "image",
          image: "docker.io/library/busybox:1.37",
          dockerCommand: "echo tick",
        }),
      );
      const imagePayload = create.mock.calls.at(-1)?.[0] as Record<
        string,
        unknown
      >;
      expect(imagePayload.command).toBeUndefined();
      expect(imagePayload.startCommand).toBeUndefined();
    });

    it("shows publish directory for static site and hides plan picker", async () => {
      const user = userEvent.setup();
      const { router } = renderPage();
      await pickRepo(user);
      await chooseType(router, "static_site");
      expect(screen.getByLabelText("Publish Directory")).toBeInTheDocument();
      expect(
        screen.getByText(/Leave blank to skip the build command\./),
      ).toBeInTheDocument();
      // The publish directory resolves from the Root Directory (w4/642).
      expect(
        screen.getByText(/or \. for the Root Directory itself/),
      ).toBeInTheDocument();
      expect(screen.queryByText(/for the repository root\)/)).toBeNull();
      expect(screen.queryByText("Free")).not.toBeInTheDocument();
    });

    it("shows no-public-url note for private service", async () => {
      const user = userEvent.setup();
      const { router } = renderPage();
      await pickRepo(user);
      await chooseType(router, "private_service");
      expect(screen.getByText(/no public URL/i)).toBeInTheDocument();
    });

    it("shows no-public-url note for background worker", async () => {
      const user = userEvent.setup();
      const { router } = renderPage();
      await pickRepo(user);
      await chooseType(router, "background_worker");
      expect(screen.getByText(/no public URL/i)).toBeInTheDocument();
    });

    it("hides schedule, command, and publish-path for web service (default)", async () => {
      const user = userEvent.setup();
      renderPage();
      await pickRepo(user);
      expect(screen.queryByLabelText("Schedule")).not.toBeInTheDocument();
      expect(screen.queryByLabelText("Command")).not.toBeInTheDocument();
      expect(
        screen.queryByLabelText("Publish Directory"),
      ).not.toBeInTheDocument();
    });
  });

  describe("cron job validation", () => {
    // "99 99 * * *": five fields but minute/hour out of range; a field-count-only
    // check let it through to the operator, which flipped the service to Failed.
    // "*/0 * * * *": classifying a zero step used to expand it forever, freezing
    // the tab (w5/070). Repo and command are filled, so the schedule alone
    // is refused.
    it.each(["* * *", "99 99 * * *", "*/0 * * * *"])(
      "deploys nothing and shows the format error for %j",
      async (schedule) => {
        const user = userEvent.setup();
        const { router } = renderPage();
        await pickRepo(user);
        await chooseType(router, "cron_job");
        await user.type(screen.getByLabelText("Command"), "npm run job");
        await user.type(screen.getByLabelText("Schedule"), schedule);
        expect(
          screen.getByText(/valid 5-field cron expression/i),
        ).toBeInTheDocument();
        await user.click(screen.getByRole("button", { name: /^Deploy / }));
        expect(create).not.toHaveBeenCalled();
        expect(screen.getByLabelText("Schedule")).toHaveFocus();
      },
    );

    it("tells a never-firing schedule apart from an out-of-range one", async () => {
      const user = userEvent.setup();
      const { router } = renderPage();
      await pickRepo(user);
      await chooseType(router, "cron_job");
      const schedule = screen.getByLabelText("Schedule");
      await user.type(schedule, "0 0 31 2 *");
      expect(screen.getByText(/never fires/i)).toBeInTheDocument();

      await user.clear(schedule);
      await user.type(schedule, "0 0 99 2 *");
      expect(screen.queryByText(/never fires/i)).not.toBeInTheDocument();
      expect(
        screen.getByText(/valid 5-field cron expression/i),
      ).toBeInTheDocument();
    });

    it("shows a human-readable preview in the header's words for every valid schedule (w35/m935)", async () => {
      const user = userEvent.setup();
      const { router } = renderPage();
      await pickRepo(user);
      await chooseType(router, "cron_job");
      const schedule = screen.getByLabelText("Schedule");
      await user.type(schedule, "0 0 * * *");
      expect(screen.getByText("at 12:00 AM UTC")).toBeInTheDocument();

      // Schedules the old describeCron helper left blank now preview via describeCronRun.
      await user.clear(schedule);
      await user.type(schedule, "0 0 * * 1-5");
      expect(
        screen.getByText("at 12:00 AM UTC, Monday through Friday"),
      ).toBeInTheDocument();

      await user.clear(schedule);
      await user.type(schedule, "*/40 * * * *");
      expect(screen.getByText("every 40 minutes")).toBeInTheDocument();
    });

    // w4/m188 + w35/m935: schedule previews follow the active language using
    // cronstrue (`describeCronRun`), matching the service detail header.
    it("localizes the schedule preview with the active language", async () => {
      const user = userEvent.setup();
      const { router } = renderPage();
      await pickRepo(user);
      await chooseType(router, "cron_job");
      const schedule = screen.getByLabelText("Schedule");
      await user.type(schedule, "*/5 * * * *");
      expect(screen.getByText("every 5 minutes")).toBeInTheDocument();
      try {
        await act(() => i18n.changeLanguage("zh"));
        expect(screen.getByText("每隔 5 分钟")).toBeInTheDocument();
        await user.clear(schedule);
        await user.type(schedule, "0 0 * * MON");
        expect(
          screen.getByText("在 UTC 上午 12:00, 仅星期一"),
        ).toBeInTheDocument();
        await user.clear(schedule);
        await user.type(schedule, "*/40 * * * *");
        expect(screen.getByText("每隔 40 分钟")).toBeInTheDocument();
      } finally {
        await act(() => i18n.changeLanguage("en"));
      }
    });

    it("submits with type=cron_job, schedule, startCommand (no redundant command or publishPath)", async () => {
      const user = userEvent.setup();
      const { router } = renderPage();
      await pickRepo(user);
      await chooseType(router, "cron_job");
      await user.type(screen.getByLabelText("Schedule"), "0 0 * * *");
      await user.type(screen.getByLabelText("Command"), "python job.py");
      await user.click(screen.getByRole("button", { name: /^Deploy / }));
      expect(create).toHaveBeenCalledWith(
        expect.objectContaining({
          type: "cron_job",
          schedule: "0 0 * * *",
          runtime: "node",
          buildCommand: "npm install",
          startCommand: "python job.py",
        }),
      );
      const callArg = create.mock.calls[0][0] as Record<string, unknown>;
      expect(callArg.command).toBeUndefined();
      expect(callArg.publishPath).toBeUndefined();
    });

    it("submits with type=static_site and publishPath but no schedule or command", async () => {
      const user = userEvent.setup();
      const { router } = renderPage();
      await pickRepo(user);
      await chooseType(router, "static_site");
      await user.type(screen.getByLabelText("Publish Directory"), "dist");
      await user.click(screen.getByRole("button", { name: /^Deploy / }));
      expect(create).toHaveBeenCalledWith(
        expect.objectContaining({
          type: "static_site",
          publishPath: "dist",
        }),
      );
      const callArg = create.mock.calls[0][0] as Record<string, unknown>;
      expect(callArg.schedule).toBeUndefined();
      expect(callArg.command).toBeUndefined();
    });

    // w4/332: bex-api refuses a static site with no publish directory, so a
    // blank or whitespace one is never sent.
    it("asks a static site for its publish directory, and another type for none", async () => {
      const user = userEvent.setup();
      const { router } = renderPage();
      await pickRepo(user);
      await chooseType(router, "static_site");
      const deploy = () => screen.getByRole("button", { name: /^Deploy / });
      const field = screen.getByLabelText("Publish Directory");
      await user.type(field, "   ");
      // Nothing is marked before a press, as on Render.
      expect(field).toHaveAttribute("aria-invalid", "false");
      await expectPressMarksFields({
        user,
        button: deploy,
        create,
        fields: { "Publish Directory": { says: "Required", fill: "." } },
      });
      // Switching to a type that hides the field drops the requirement.
      await user.clear(field);
      await chooseType(router, "web_service");
      await user.click(deploy());
      expect(create).toHaveBeenCalledWith(
        expect.objectContaining({ type: "web_service" }),
      );
    });

    // w21/050: what bex-api (or the operator, at deploy) refuses is marked in
    // its field before Deploy Service, as the Settings editors mark it.
    it("marks a publish directory that leaves the repository, and deploys without it", async () => {
      const user = userEvent.setup();
      const { router } = renderPage();
      await pickRepo(user);
      await chooseType(router, "static_site");
      const field = screen.getByLabelText("Publish Directory");
      await user.type(field, "../../../x");
      expect(field).toHaveAttribute("aria-invalid", "true");
      expect(field).toHaveAccessibleDescription(/leaves the repository/);
      const deploy = screen.getByRole("button", { name: /^Deploy / });
      await user.click(deploy);
      expect(create).not.toHaveBeenCalled();
      expect(field).toHaveFocus();
      await user.clear(field);
      await user.type(field, "dist");
      expect(field).not.toHaveAttribute("aria-invalid", "true");
      await user.click(deploy);
      expect(create).toHaveBeenCalledWith(
        expect.objectContaining({ publishPath: "dist" }),
      );
    });

    it("marks a Root Directory with a .. segment and an unusable PORT, and deploys with neither", async () => {
      const user = userEvent.setup();
      renderPage();
      await user.click(
        await screen.findByRole("button", { name: /acme-corp\/web-frontend/ }),
      );
      const rootDir = screen.getByLabelText("Root Directory");
      await user.type(rootDir, "../x");
      expect(rootDir).toHaveAttribute("aria-invalid", "true");
      expect(rootDir).toHaveAccessibleDescription(/no \.\. segment/);
      const deploy = screen.getByRole("button", { name: /^Deploy / });
      await user.click(deploy);
      expect(rootDir).toHaveFocus();
      await user.clear(rootDir);
      // The spellings the server normalizes still submit.
      await user.type(rootDir, "server/");
      expect(rootDir).not.toHaveAttribute("aria-invalid", "true");

      await user.type(screen.getByLabelText("Variable 1 key"), "PORT");
      const value = screen.getByLabelText("Variable 1 value");
      await user.type(value, "abc");
      expect(value).toHaveAttribute("aria-invalid", "true");
      expect(value).toHaveAccessibleDescription(/PORT must be a whole number/);
      await user.click(deploy);
      expect(value).toHaveFocus();
      expect(create).not.toHaveBeenCalled();
      await user.clear(value);
      await user.type(value, "8080");
      await user.click(deploy);
      await waitFor(() =>
        expect(create).toHaveBeenCalledWith(
          expect.objectContaining({
            rootDir: "server/",
            envVars: [{ key: "PORT", value: "8080" }],
          }),
        ),
      );
    });

    it("submits type=web_service by default with no schedule, command, or publishPath", async () => {
      const user = userEvent.setup();
      renderPage();
      await user.click(
        await screen.findByRole("button", { name: /acme-corp\/web-frontend/ }),
      );
      await user.click(screen.getByRole("button", { name: /^Deploy / }));
      expect(create).toHaveBeenCalledWith(
        expect.objectContaining({ type: "web_service" }),
      );
      const callArg = create.mock.calls[0][0] as Record<string, unknown>;
      expect(callArg.schedule).toBeUndefined();
      expect(callArg.publishPath).toBeUndefined();
    });

    it("lands a successful create on its first deploy detail page", async () => {
      const user = userEvent.setup();
      const { router } = renderPage();
      await user.click(
        await screen.findByRole("button", { name: /acme-corp\/web-frontend/ }),
      );
      await user.click(screen.getByRole("button", { name: /^Deploy / }));

      expect(await screen.findByText("deploy landing")).toBeInTheDocument();
      expect(router.state.location.pathname).toBe(
        "/services/srv-abc123/deploys/dep-first",
      );
    });

    // w1/240: a static site lives under /static, where the service loader
    // would otherwise redirect a /services landing, a second address change.
    it("lands a new static site on its first deploy under /static", async () => {
      const user = userEvent.setup();
      const { router } = renderPage();
      await pickRepo(user);
      await chooseType(router, "static_site");
      await user.type(screen.getByLabelText("Publish Directory"), "dist");
      await user.click(screen.getByRole("button", { name: /^Deploy / }));

      expect(await screen.findByText("deploy landing")).toBeInTheDocument();
      expect(router.state.location.pathname).toBe(
        "/static/srv-abc123/deploys/dep-first",
      );
    });

    it("falls back to the service page when create has no deploy record", async () => {
      create.mockResolvedValueOnce({
        id: "srv-local",
        deployId: null,
      });
      const user = userEvent.setup();
      const { router } = renderPage();
      await user.click(
        await screen.findByRole("button", { name: /acme-corp\/web-frontend/ }),
      );
      await user.click(screen.getByRole("button", { name: /^Deploy / }));

      expect(await screen.findByText("service landing")).toBeInTheDocument();
      expect(router.state.location.pathname).toBe("/services/srv-local");
    });

    it("does not navigate when create fails", async () => {
      create.mockResolvedValueOnce(null);
      const user = userEvent.setup();
      const { router } = renderPage();
      await user.click(
        await screen.findByRole("button", { name: /acme-corp\/web-frontend/ }),
      );
      await user.click(screen.getByRole("button", { name: /^Deploy / }));

      expect(create).toHaveBeenCalled();
      expect(router.state.location.pathname).toBe("/");
      expect(screen.getByLabelText("Name")).toHaveValue("web-frontend");
    });
  });
});

// w4/329 (a770): while the compute catalog loads, the plan region rendered one
// 80px block, then grew to the ready grid (280px desktop / 584px mobile for
// Web) and pushed the Project control down. It now previews the ready grid's
// slots for the service type — the full ladder, or the paid-only ladder — and
// swaps to the real cards in place. The pixel match is a browser measurement
// (compiled CSS: 258/562px Web, 176/480px Private, identical to the ready
// grid); this pins the slots per type.
// Render looks a typed branch up before it creates, takes the repository's
// spelling, and reads a pasted folder page by its longest real branch
// (w2/m863).
describe("NewServicePage Branch check (w2/m863)", () => {
  const NOT_FOUND =
    "Branch not found in this repository. Choose another branch.";
  const FAILED = "Couldn't check that branch. Try again.";

  it("refuses a branch the repository lacks with Render's sentence, and goes to it", async () => {
    checkBranch.mockResolvedValueOnce({ status: "missing" });
    const user = userEvent.setup();
    renderPage();
    await pickRepo(user);
    const branch = screen.getByLabelText(/^Branch/);
    await user.clear(branch);
    await user.type(branch, "nope");
    await user.click(screen.getByRole("button", { name: /^Deploy / }));

    await waitFor(() =>
      expect(branch).toHaveAccessibleDescription(
        expect.stringContaining(NOT_FOUND),
      ),
    );
    expect(branch).toHaveFocus();
    expect(screen.getByText(/^There are errors above/)).toBeInTheDocument();
    expect(checkBranch).toHaveBeenCalledWith(REPO.cloneUrl, "nope", undefined);
    expect(create).not.toHaveBeenCalled();

    await user.type(branch, "s");
    expect(screen.queryByRole("alert")).not.toBeInTheDocument();
    expect(screen.getByRole("button", { name: /^Deploy / })).toBeEnabled();
  });

  it("creates with the repository's spelling of a typed branch", async () => {
    checkBranch.mockResolvedValueOnce({ status: "found", name: "Release" });
    const user = userEvent.setup();
    renderPage();
    await pickRepo(user);
    await user.clear(screen.getByLabelText(/^Branch/));
    await user.type(screen.getByLabelText(/^Branch/), "release");
    await user.click(screen.getByRole("button", { name: /^Deploy / }));

    await waitFor(() =>
      expect(create).toHaveBeenCalledWith(
        expect.objectContaining({ repo: REPO.cloneUrl, branch: "Release" }),
      ),
    );
    expect(checkBranch).toHaveBeenCalledWith(
      REPO.cloneUrl,
      "release",
      undefined,
    );
  });

  it("says a failed lookup, and lets Deploy try again", async () => {
    checkBranch
      .mockResolvedValueOnce({ status: "failed" })
      .mockResolvedValueOnce({ status: "found", name: "dev" });
    const user = userEvent.setup();
    renderPage();
    await pickRepo(user);
    await user.clear(screen.getByLabelText(/^Branch/));
    await user.type(screen.getByLabelText(/^Branch/), "dev");
    await user.click(screen.getByRole("button", { name: /^Deploy / }));

    expect(await screen.findByText(FAILED)).toBeInTheDocument();
    expect(create).not.toHaveBeenCalled();
    expect(screen.getByRole("button", { name: /^Deploy / })).toBeEnabled();
    await user.click(screen.getByRole("button", { name: /^Deploy / }));
    await waitFor(() =>
      expect(create).toHaveBeenCalledWith(
        expect.objectContaining({ branch: "dev" }),
      ),
    );
  });

  it("looks up no branch when the picked repository's default deploys", async () => {
    const user = userEvent.setup();
    renderPage();
    await pickRepo(user);
    const branch = screen.getByLabelText(/^Branch/);
    await user.clear(branch);
    await user.type(branch, "main");
    await user.click(screen.getByRole("button", { name: /^Deploy / }));
    await waitFor(() =>
      expect(create).toHaveBeenCalledWith(
        expect.objectContaining({ branch: "main" }),
      ),
    );
    expect(checkBranch).not.toHaveBeenCalled();
  });

  it("keeps a typed branch when the repository cannot be read", async () => {
    const user = userEvent.setup();
    renderPage();
    await pickRepo(user);
    const branch = screen.getByLabelText(/^Branch/);
    await user.clear(branch);
    await user.type(branch, "feature/x");
    await user.click(screen.getByRole("button", { name: /^Deploy / }));
    await waitFor(() =>
      expect(create).toHaveBeenLastCalledWith(
        expect.objectContaining({ branch: "feature/x" }),
      ),
    );
    expect(checkBranch).toHaveBeenCalledWith(
      REPO.cloneUrl,
      "feature/x",
      undefined,
    );
  });

  it("fills Branch with the longest real branch of a pasted folder page, and the folder with the rest", async () => {
    refBranch.mockResolvedValueOnce("feature/x");
    const user = userEvent.setup();
    renderPage();
    await user.click(
      await screen.findByRole("tab", { name: /Public Git URL/i }),
    );
    const url = screen.getByPlaceholderText("https://github.com/you/your-repo");
    await user.click(url);
    await user.paste("https://github.com/acme/app/tree/feature/x/web/api");
    await user.tab();

    expect(url).toHaveValue("https://github.com/acme/app");
    await waitFor(() =>
      expect(screen.getByLabelText(/^Branch/)).toHaveValue("feature/x"),
    );
    expect(screen.getByLabelText(/^Root Directory/)).toHaveValue("web/api");
    expect(refBranch).toHaveBeenCalledWith(
      "https://github.com/acme/app",
      "feature/x/web/api",
    );
  });

  // w3-routine/323
  it("goes back to a blank Branch for another repository's plain URL", async () => {
    refBranch.mockResolvedValueOnce("ag/test-branch");
    const user = userEvent.setup();
    renderPage();
    await user.click(
      await screen.findByRole("tab", { name: /Public Git URL/i }),
    );
    const url = screen.getByPlaceholderText("https://github.com/you/your-repo");
    await user.click(url);
    await user.paste("https://github.com/acme/app/tree/ag/test-branch");
    await user.tab();
    await waitFor(() =>
      expect(screen.getByLabelText(/^Branch/)).toHaveValue("ag/test-branch"),
    );

    await user.clear(url);
    await user.paste("https://github.com/acme/other");
    await user.tab();
    expect(screen.getByLabelText(/^Branch/)).toHaveValue("");
    expect(refBranch).toHaveBeenCalledTimes(1);
  });

  // w3-routine/329: Root Directory filled only while empty, so the first
  // link's folder stayed for every later repository, on both Git tabs.
  it("gives each repository its own link's folder, or none", async () => {
    const user = userEvent.setup();
    renderPage();
    await user.click(
      await screen.findByRole("tab", { name: /Public Git URL/i }),
    );
    const url = screen.getByPlaceholderText("https://github.com/you/your-repo");
    const enter = async (value: string) => {
      await user.clear(url);
      await user.paste(value);
      await user.tab();
    };
    const folder = () => screen.getByLabelText(/^Root Directory/);

    await user.click(url);
    await enter(
      "https://github.com/vercel/next.js/tree/canary/examples/hello-world",
    );
    await waitFor(() => expect(folder()).toHaveValue("examples/hello-world"));

    await enter(
      "https://github.com/withastro/astro/tree/main/examples/minimal",
    );
    await waitFor(() => expect(folder()).toHaveValue("examples/minimal"));
    expect(screen.getByLabelText(/^Branch/)).toHaveValue("main");

    await enter("https://github.com/octocat/Hello-World");
    expect(folder()).toHaveValue("");

    await enter(
      "https://github.com/withastro/astro/tree/main/examples/minimal",
    );
    await waitFor(() => expect(folder()).toHaveValue("examples/minimal"));
    await user.click(screen.getByRole("tab", { name: "GitHub" }));
    await pickRepo(user);
    expect(folder()).toHaveValue("");
    await user.click(screen.getByRole("button", { name: /^Deploy / }));
    await waitFor(() =>
      expect(create).toHaveBeenCalledWith(
        expect.objectContaining({ repo: REPO.cloneUrl, rootDir: undefined }),
      ),
    );
  });

  it("drops a pasted page's branch when the URL changed before it was read", async () => {
    let answer: (branch: string) => void = () => {};
    refBranch.mockReturnValueOnce(
      new Promise((resolve) => {
        answer = resolve;
      }),
    );
    const user = userEvent.setup();
    renderPage();
    await user.click(
      await screen.findByRole("tab", { name: /Public Git URL/i }),
    );
    const url = screen.getByPlaceholderText("https://github.com/you/your-repo");
    await user.click(url);
    await user.paste("https://github.com/acme/app/tree/feature/x/web");
    await user.tab();
    await user.clear(url);
    await user.paste("https://github.com/acme/other");
    await user.type(screen.getByLabelText(/^Branch/), "dev");
    await act(async () => answer("feature/x"));

    expect(screen.getByLabelText(/^Branch/)).toHaveValue("dev");
    expect(screen.getByLabelText(/^Root Directory/)).toHaveValue("");
  });

  it("leaves Branch and Root Directory empty when no start of the page's path is a branch, so the default branch deploys", async () => {
    refBranch.mockResolvedValueOnce("");
    const user = userEvent.setup();
    renderPage();
    await user.click(
      await screen.findByRole("tab", { name: /Public Git URL/i }),
    );
    const url = screen.getByPlaceholderText("https://github.com/you/your-repo");
    await user.click(url);
    await user.paste("https://github.com/acme/app/tree/feature/x/web");
    await user.tab();

    await waitFor(() => expect(refBranch).toHaveBeenCalled());
    expect(url).toHaveValue("https://github.com/acme/app");
    expect(screen.getByLabelText(/^Branch/)).toHaveValue("");
    expect(screen.getByLabelText(/^Root Directory/)).toHaveValue("");
  });

  it("splits at the first segment when the repository cannot be read", async () => {
    const user = userEvent.setup();
    renderPage();
    await user.click(
      await screen.findByRole("tab", { name: /Public Git URL/i }),
    );
    const url = screen.getByPlaceholderText("https://github.com/you/your-repo");
    await user.click(url);
    await user.paste("https://github.com/acme/app/tree/feature/x/web");
    await user.tab();

    await waitFor(() =>
      expect(screen.getByLabelText(/^Branch/)).toHaveValue("feature"),
    );
    expect(screen.getByLabelText(/^Root Directory/)).toHaveValue("x/web");
  });
});

// w3-routine/m835: only a picked GitHub repository's runtime was read, so a
// Python repository's URL deployed with Node's commands.
describe("NewServicePage runtime of the repository", () => {
  const FLASK = "https://github.com/render-examples/flask-hello-world";
  const OTHER = "https://github.com/render-examples/go-gin";
  const NODE = ["Node", "npm install", "npm start"];
  const PYTHON = [
    "Python 3",
    "pip install -r requirements.txt",
    "gunicorn app:app",
  ];
  beforeEach(() => {
    workspaceState.currentWorkspaceId = "tea-1";
  });
  afterEach(() => {
    workspaceState.currentWorkspaceId = null;
    client.setLink(ApolloLink.empty());
  });

  const values = () => [
    screen.getByRole("combobox", { name: /Runtime/i }).textContent,
    ...[/^Build Command/, /^Start Command/].map(
      (label) => screen.getByLabelText<HTMLInputElement>(label).value,
    ),
  ];
  /** Opens the page on its Public Git URL tab. */
  async function publicTab(type: ServiceType = "web_service") {
    const user = userEvent.setup();
    renderPage(`/?type=${type}`);
    await user.click(
      await screen.findByRole("tab", { name: /Public Git URL/i }),
    );
    const url = screen.getByPlaceholderText("https://github.com/you/your-repo");
    return {
      user,
      paste: async (value: string) => {
        await user.clear(url);
        await user.click(url);
        await user.paste(value);
      },
    };
  }

  it("turns the form to a public repository's own, asked for once its URL has settled", async () => {
    const asked = holdRepoRuntimes(client);
    const { user, paste } = await publicTab();
    await paste("https://github.com/render-examples");
    await user.keyboard("/flask-hello-world");
    await waitFor(() => expect(asked).toHaveLength(1));
    expect(asked[0]).toMatchObject({
      repo: FLASK,
      branch: null,
      rootDir: null,
    });
    expect(values()).toEqual(NODE);

    act(() => asked[0].answer("python"));
    await waitFor(() => expect(values()).toEqual(PYTHON));
    await user.click(screen.getByRole("button", { name: /^Deploy / }));
    await waitFor(() =>
      expect(create).toHaveBeenCalledWith(
        expect.objectContaining({
          repo: FLASK,
          runtime: "python",
          buildCommand: PYTHON[1],
          startCommand: PYTHON[2],
        }),
      ),
    );
    expect(asked).toHaveLength(1);
  });

  // w3-routine/358: which other hosts are read is bex-api's to say.
  it.each([
    "https://gitlab.com/acme/platform/api",
    "https://bitbucket.org/acme/api",
  ])("starts on the runtime of %s too", async (repo) => {
    const asked = holdRepoRuntimes(client);
    const { paste } = await publicTab();
    await paste(repo);
    await waitFor(() => expect(asked).toHaveLength(1));
    expect(asked[0]).toMatchObject({ repo, branch: null, rootDir: null });
    act(() => asked[0].answer("go"));
    await waitFor(() =>
      expect(values()).toEqual(["Go", "go build -o app .", "./app"]),
    );
  });

  it("gives a slow answer to no other repository, and each one its own", async () => {
    const asked = holdRepoRuntimes(client);
    const { paste } = await publicTab();
    await paste(FLASK);
    await waitFor(() => expect(asked).toHaveLength(1));
    await paste(OTHER);
    act(() => asked[0].answer("python"));
    await waitFor(() => expect(asked).toHaveLength(2));
    expect(values()).toEqual(NODE);
    act(() => asked[1].answer("go"));
    await waitFor(() =>
      expect(values()).toEqual(["Go", "go build -o app .", "./app"]),
    );

    await paste(FLASK);
    expect(values()).toEqual(NODE);
    await waitFor(() => expect(asked).toHaveLength(3));
    act(() => asked[2].answer("python"));
    await waitFor(() => expect(values()).toEqual(PYTHON));
  });

  it("keeps what was set before the answer, and shows it again after another repository's", async () => {
    const asked = holdRepoRuntimes(client, { [OTHER]: "go" });
    const { user, paste } = await publicTab();
    await paste(FLASK);
    await waitFor(() => expect(asked).toHaveLength(1));
    await user.type(screen.getByLabelText(/^Start Command/), " -- --port 80");
    const own = ["Node", "npm install", "npm start -- --port 80"];
    await act(async () => asked[0].answer("python"));
    expect(values()).toEqual(own);

    await paste(OTHER);
    await waitFor(() => expect(values()[0]).toBe("Go"));
    await paste(FLASK);
    expect(values()).toEqual(own);
  });

  it.each(["answer", "fail"] as const)(
    "stays as it is, with nothing shown, when the repository cannot be read (%s)",
    async (how) => {
      const asked = holdRepoRuntimes(client);
      const { paste } = await publicTab();
      await paste(FLASK);
      await waitFor(() => expect(asked).toHaveLength(1));
      await act(async () => asked[0][how](null));
      expect(values()).toEqual(NODE);
      expect(screen.queryByRole("alert")).not.toBeInTheDocument();
    },
  );

  it("reads a pasted link at its branch and folder, once the form has them", async () => {
    let branchRead: (branch: string) => void = () => {};
    refBranch.mockReturnValueOnce(
      new Promise((resolve) => {
        branchRead = resolve;
      }),
    );
    const asked = holdRepoRuntimes(client);
    const { user, paste } = await publicTab();
    await paste(`${OTHER}/tree/feature/x/services/api`);
    await user.tab();
    // Longer than a typed URL takes to settle: the link is still being read.
    await new Promise((resolve) => setTimeout(resolve, 600));
    expect(asked).toHaveLength(0);

    await act(async () => branchRead("feature/x"));
    await waitFor(() => expect(asked).toHaveLength(1));
    expect(asked[0]).toMatchObject({
      repo: OTHER,
      branch: "feature/x",
      rootDir: "services/api",
    });
    act(() => asked[0].answer("docker"));
    await waitFor(() =>
      expect(
        screen.getByRole("combobox", { name: /Runtime/i }),
      ).toHaveTextContent("Docker"),
    );
  });

  it("asks at once for a picked repository, and again for another Root Directory", async () => {
    const asked = holdRepoRuntimes(client);
    const user = userEvent.setup();
    renderPage();
    await pickRepo(user);
    expect(asked).toMatchObject([
      { repo: REPO.cloneUrl, branch: "main", rootDir: null },
    ]);
    act(() => asked[0].answer("go"));
    await waitFor(() => expect(values()[0]).toBe("Go"));

    await user.type(screen.getByLabelText(/^Root Directory/), "api");
    await waitFor(() => expect(asked).toHaveLength(2));
    expect(asked[1]).toMatchObject({ repo: REPO.cloneUrl, rootDir: "api" });
    act(() => asked[1].answer("python"));
    await waitFor(() => expect(values()).toEqual(PYTHON));
  });

  // w3-routine/351: Enter there comes before the answer that a click on Deploy
  // would find.
  it("deploys from Root Directory with the runtime its folder turns out to have", async () => {
    const asked = holdRepoRuntimes(client);
    const user = userEvent.setup();
    renderPage();
    await pickRepo(user);
    await act(async () => asked[0].answer("go"));
    await user.type(screen.getByLabelText(/^Root Directory/), "api{Enter}");
    await waitFor(() => expect(asked).toHaveLength(2));
    expect(screen.getByRole("button", { name: /^Deploy / })).toBeDisabled();
    expect(create).not.toHaveBeenCalled();

    await act(async () => asked[1].answer("python"));
    await waitFor(() =>
      expect(create).toHaveBeenCalledWith(
        expect.objectContaining({
          rootDir: "api",
          runtime: "python",
          buildCommand: PYTHON[1],
          startCommand: PYTHON[2],
        }),
      ),
    );
    expect(create).toHaveBeenCalledTimes(1);
  });

  it("reads a pasted link on Enter in its field, and deploys nothing", async () => {
    refBranch.mockResolvedValueOnce("dev");
    const { user, paste } = await publicTab();
    await paste(`${OTHER}/tree/dev/api`);
    await user.keyboard("{Enter}");
    await waitFor(() =>
      expect(screen.getByLabelText(/^Root Directory/)).toHaveValue("api"),
    );
    expect(screen.getByLabelText(/^Branch/)).toHaveValue("dev");
    await user.keyboard("{Enter}");
    expect(create).not.toHaveBeenCalled();
  });

  it("asks for no static site's, and for the same repository's once it is a web service", async () => {
    const asked = holdRepoRuntimes(client, { [REPO.cloneUrl]: "go" });
    const user = userEvent.setup();
    const { router } = renderPage("/?type=static_site");
    await pickRepo(user);
    await screen.findByLabelText(/^Publish Directory/);
    expect(asked).toHaveLength(0);
    await chooseType(router, "web_service");
    await waitFor(() => expect(values()[0]).toBe("Go"));
  });
});

// w3-routine/332: every field but Branch and Root Directory stayed for the next
// repository, which was then built with the last one's paths and commands.
describe("NewServicePage for another repository", () => {
  it("starts Publish Directory, Build Command and the variables afresh for another repository, and keeps them for the same one", async () => {
    const user = userEvent.setup();
    renderPage("/?type=static_site");
    await user.click(
      await screen.findByRole("tab", { name: /Public Git URL/i }),
    );
    const url = () =>
      screen.getByPlaceholderText("https://github.com/you/your-repo");
    const enter = async (value: string) => {
      await user.clear(url());
      await user.type(url(), value);
      await user.tab();
    };
    const values = () =>
      [/^Name/, /^Publish Directory/, /^Build Command/, "Variable 1 key"].map(
        (label) => screen.getByLabelText<HTMLInputElement>(label).value,
      );
    const typed = ["docs-site", "old/dist", "make old", "OLD_KEY"];

    await enter("https://github.com/acme/docs");
    await user.type(screen.getByLabelText(/^Name/), "-site");
    await user.type(screen.getByLabelText(/^Publish Directory/), "old/dist");
    await user.type(screen.getByLabelText(/^Build Command/), "make old");
    await user.type(screen.getByLabelText("Variable 1 key"), "OLD_KEY");
    expect(values()).toEqual(typed);

    await user.click(screen.getByRole("tab", { name: "GitHub" }));
    await user.click(screen.getByRole("tab", { name: /Public Git URL/i }));
    expect(values()).toEqual(typed);
    // Typed key by key, the same repository's URL names others on the way.
    await enter("https://github.com/acme/docs.git");
    expect(values()).toEqual(typed);

    await enter("https://github.com/acme/site");
    expect(values()).toEqual(["site", "", "", ""]);
    await user.type(screen.getByLabelText(/^Publish Directory/), "public");
    await user.click(screen.getByRole("button", { name: /^Deploy / }));
    await waitFor(() =>
      expect(create).toHaveBeenCalledWith(
        expect.objectContaining({
          name: "site",
          repo: "https://github.com/acme/site",
          publishPath: "public",
          buildCommand: undefined,
          envVars: [],
        }),
      ),
    );
  });

  it("starts a Docker build's paths and command afresh for another picked repository", async () => {
    reposState.repos = [
      REPO,
      {
        ...REPO,
        id: 1002,
        fullName: "acme-corp/api",
        htmlUrl: "https://github.com/acme-corp/api",
        cloneUrl: "https://github.com/acme-corp/api.git",
      },
    ];
    const user = userEvent.setup();
    renderPage();
    await pickRepo(user);
    const runtime = () => screen.getByRole("combobox", { name: /Runtime/i });
    const toDocker = async () => {
      await user.click(runtime());
      await user.click(screen.getByRole("option", { name: "Docker" }));
    };
    await toDocker();
    await openAdvanced(user);
    const fields = [
      ["Docker Build Context Directory", "old"],
      ["Dockerfile Path", "old/Dockerfile"],
      ["Docker Command", "./old"],
      [/^Health Check Path/, "/old"],
    ] as const;
    for (const [label, value] of fields) {
      await user.type(screen.getByLabelText(label), value);
    }
    clearNameConflict.mockClear();

    await user.click(screen.getByRole("button", { name: "Change source" }));
    await user.click(screen.getByRole("button", { name: /acme-corp\/api/ }));
    expect(runtime()).toHaveTextContent("Node");
    await toDocker();
    for (const [label] of fields) {
      expect(screen.getByLabelText(label)).toHaveValue("");
    }
    // A name refused for the last repository is not this one's.
    expect(clearNameConflict).toHaveBeenCalled();
  });

  // w3-routine/334: the image is typed into the page, so its tag can be wrong
  // once the form below is filled in.
  it("keeps an image's settings while its tag is corrected, and starts afresh for another image", async () => {
    const user = userEvent.setup();
    renderPage();
    await user.click(
      await screen.findByRole("tab", { name: /Existing Image/i }),
    );
    const field = screen.getByPlaceholderText("docker.io/library/nginx:latest");
    const enter = async (image: string) => {
      await user.clear(field);
      await user.type(field, image);
    };
    await enter("ghcr.io/acme/web:1.27");
    await openAdvanced(user);
    await user.type(screen.getByLabelText(/^Name/), "-site");
    await user.type(screen.getByLabelText(/^Docker Command/), "serve");
    await user.type(screen.getByLabelText(/^Health Check Path/), "/old");
    await user.type(screen.getByLabelText("Variable 1 key"), "OLD_KEY");
    const values = () =>
      [/^Name/, /^Docker Command/, /^Health Check Path/, "Variable 1 key"].map(
        (label) => screen.getByLabelText<HTMLInputElement>(label).value,
      );
    const typed = ["web-site", "serve", "/old", "OLD_KEY"];
    expect(values()).toEqual(typed);

    // The stand-in cannot read a "private" image.
    await enter("ghcr.io/acme/web:private");
    expect(screen.getByRole("alert")).toHaveTextContent(
      /No public image found/,
    );
    await enter("ghcr.io/acme/web:1.28");
    expect(values()).toEqual(typed);

    await enter("ghcr.io/acme/worker:1");
    expect(values()).toEqual(["worker", "", "", ""]);
  });
});

describe("NewServicePage plan region while the catalog loads (w4/329)", () => {
  // The ready list shows CREATE_PLAN_ROWS plans and "Show all plans" (every
  // ladder is longer than that plus one), so the preview draws those rows and
  // the button's slot, whatever the type's ladder.
  it.each([
    ["web_service", 7],
    ["private_service", 6],
    ["background_worker", 6],
    ["cron_job", 6],
  ])("%s previews the collapsed list's inert rows", async (type, tiers) => {
    instanceTypesState.instanceTypes = [];
    instanceTypesState.loading = true;
    const user = userEvent.setup();
    renderPage(`/?type=${type}`);
    await pickRepo(user);
    const label = await screen.findByText("Compute Plan");
    const region = label.closest(".grid") as HTMLElement;
    const preview = region.querySelector('[aria-hidden="true"]')!;
    expect(tiers).toBeGreaterThan(CREATE_PLAN_ROWS + 1);
    const rows = Array.from(preview.children).filter((child) =>
      child.className.includes("rounded-md border"),
    );
    expect(rows).toHaveLength(CREATE_PLAN_ROWS);
    expect(preview.children).toHaveLength(CREATE_PLAN_ROWS + 1);
    expect(within(region).queryByRole("radio")).toBeNull();
  });

  it("previews nothing for a static site", async () => {
    instanceTypesState.instanceTypes = [];
    const user = userEvent.setup();
    renderPage("/?type=static_site");
    await pickRepo(user);
    expect(screen.queryByText("Compute Plan")).toBeNull();
  });
});

// w4/m218 (a785): a settled catalog error left the plan region as a pending
// preview forever. It now explains itself with an in-place Retry, Deploy stays
// off without a plan, and the draft survives the recovery.
describe("NewServicePage with a failed plan catalog (w4/m218)", () => {
  it("explains the failure, retries in place and keeps the draft", async () => {
    const user = userEvent.setup();
    instanceTypesState.instanceTypes = [];
    instanceTypesState.error = new Error("catalog unavailable");
    const retry = vi.mocked(instanceTypesState.retry);
    retry.mockClear();
    renderPage("/?type=web_service");
    await pickRepo(user);

    const alert = await screen.findByRole("alert");
    expect(alert).toHaveTextContent("Plans couldn't load");
    expect(within(alert.parentElement!).queryAllByRole("radio")).toHaveLength(
      0,
    );
    const name = screen.getByLabelText("Name");
    await user.clear(name);
    await user.type(name, "qa-a785-web");
    await user.click(within(alert).getByRole("button", { name: "Try again" }));
    expect(retry).toHaveBeenCalledOnce();

    instanceTypesState.instanceTypes = [FREE, STARTER];
    instanceTypesState.error = undefined;
    await user.type(name, "x"); // any render
    expect(screen.getByLabelText("Name")).toHaveValue("qa-a785-webx");
    expect(screen.getByRole("radio", { name: /Free/ })).toHaveAttribute(
      "aria-checked",
      "true",
    );
    expect(screen.queryByText("Plans couldn't load")).toBeNull();
  });
});

it("keeps the service form, Start Command included, inside the hydration fieldset (w4/m219)", async () => {
  const user = userEvent.setup();
  renderPage("/?type=web_service");
  await pickRepo(user);
  const fieldset = (await screen.findByLabelText("Name")).closest("fieldset");
  expect(fieldset).not.toBeNull();
  expect(fieldset).toContainElement(screen.getByLabelText("Start Command"));
});

describe("NewServicePage Build Source tab (w2/m612 t003)", () => {
  beforeEach(() => {
    buildSourcesState.loading = false;
    buildSourcesState.error = undefined;
    buildSourcesState.sources = [
      {
        id: "bds-native",
        name: "Mono Node",
        source: "https://github.com/acme/mono",
        kind: "git",
        branch: "main",
        // Its Render region, which the page neither shows nor sends: the
        // service runs in bex's one data center (w10/m1021).
        region: "oregon",
        nativeRuntime: "node",
      },
      {
        id: "bds-image",
        name: "Prebuilt Nginx",
        source: "nginx:1.27",
        kind: "image",
        branch: null,
        region: null,
        nativeRuntime: null,
      },
    ];
  });

  it("offers Build source tab on web/pserv/worker/cron and omits it on static_site", async () => {
    for (const type of [
      "web_service",
      "private_service",
      "background_worker",
      "cron_job",
    ] as const) {
      const { unmount } = renderPage(`/?type=${type}`);
      expect(
        await screen.findByRole("tab", { name: "Build source" }),
      ).toBeInTheDocument();
      unmount();
    }

    renderPage("/?type=static_site");
    await screen.findByRole("tab", { name: "GitHub" });
    expect(
      screen.queryByRole("tab", { name: "Build source" }),
    ).not.toBeInTheDocument();
  });

  // w10/m1021: a service links a Build Source whatever region each names
  // (ADR128 D5), so the page has no region-match notice, states the data
  // center the service will run in, and the create names no region.
  it("adapts fields for a native git Build Source and submits buildSourceId + startCommand, and no region", async () => {
    const forget = answerDefaultDataCenter(client);
    try {
      create.mockResolvedValue({ id: "srv-bds-1", deployId: "dep-bds-1" });
      const user = userEvent.setup();
      renderPage("/?type=web_service");

      await user.click(
        await screen.findByRole("tab", { name: "Build source" }),
      );
      await user.click(screen.getByRole("combobox", { name: "Build source" }));
      await user.click(
        await screen.findByRole("option", { name: /Mono Node/ }),
      );

      // Source-owned fields are hidden; Start Command is shown, and no
      // region notice.
      expect(screen.queryByLabelText("Runtime")).not.toBeInTheDocument();
      expect(screen.queryByLabelText(/^Branch/)).not.toBeInTheDocument();
      expect(screen.queryByLabelText("Build Command")).not.toBeInTheDocument();
      expect(
        screen.queryByTestId("build-source-region-notice"),
      ).not.toBeInTheDocument();
      expect(screen.queryByText(/oregon/i)).not.toBeInTheDocument();
      await expectDataCenterRowAndNoRegion();
      const startInput = screen.getByLabelText("Start Command");
      expect(startInput).toHaveValue("npm start");

      await user.click(screen.getByRole("button", { name: /^Deploy / }));
      await waitFor(() =>
        expect(create).toHaveBeenCalledWith(
          expect.objectContaining({
            buildSourceId: "bds-native",
            startCommand: "npm start",
            runtime: undefined,
          }),
        ),
      );
      expect(create.mock.calls[0]?.[0]?.repo).toBeUndefined();
      expect(create.mock.calls[0]?.[0]).not.toHaveProperty("region");
    } finally {
      forget();
    }
  });

  // w3-routine/334: a Python service was created to run `npm start`.
  it("starts another Build Source on its own Start Command, with no Health Check Path, and keeps both for the same one", async () => {
    buildSourcesState.sources.push({
      ...buildSourcesState.sources[0],
      id: "bds-python",
      name: "Mono Python",
      nativeRuntime: "python",
    });
    create.mockResolvedValue({ id: "srv-bds-py", deployId: "dep-bds-py" });
    const user = userEvent.setup();
    renderPage("/?type=web_service");
    await user.click(await screen.findByRole("tab", { name: "Build source" }));
    const pick = async (name: RegExp) => {
      await user.click(screen.getByRole("combobox", { name: "Build source" }));
      await user.click(await screen.findByRole("option", { name }));
    };
    const start = () => screen.getByLabelText("Start Command");
    const health = () => screen.getByLabelText(/^Health Check Path/);

    await pick(/Mono Node/);
    await openAdvanced(user);
    await user.type(start(), " -- --old");
    await user.type(health(), "/old");
    await pick(/Mono Node/);
    expect(start()).toHaveValue("npm start -- --old");
    expect(health()).toHaveValue("/old");

    clearNameConflict.mockClear();
    await pick(/Mono Python/);
    expect(screen.getByLabelText(/^Name/)).toHaveValue("Mono Python");
    expect(start()).toHaveValue("gunicorn app:app");
    expect(health()).toHaveValue("");
    // A name refused for the last Build Source is not this one's.
    expect(clearNameConflict).toHaveBeenCalled();
    await user.click(screen.getByRole("button", { name: /^Deploy / }));
    await waitFor(() =>
      expect(create).toHaveBeenCalledWith(
        expect.objectContaining({
          buildSourceId: "bds-python",
          startCommand: "gunicorn app:app",
          healthCheckPath: undefined,
        }),
      ),
    );
  });

  it("hides Start Command and submits optional dockerCommand for an image Build Source", async () => {
    create.mockResolvedValue({ id: "srv-bds-2", deployId: "dep-bds-2" });
    const user = userEvent.setup();
    renderPage("/?type=web_service");

    await user.click(await screen.findByRole("tab", { name: "Build source" }));
    await user.click(screen.getByRole("combobox", { name: "Build source" }));
    await user.click(
      await screen.findByRole("option", { name: /Prebuilt Nginx/ }),
    );

    expect(screen.queryByLabelText("Start Command")).not.toBeInTheDocument();
    expect(
      screen.queryByTestId("build-source-region-notice"),
    ).not.toBeInTheDocument();

    await user.click(screen.getByRole("button", { name: /Advanced/ }));
    await user.type(
      screen.getByLabelText(/^Docker Command/),
      "nginx -g 'daemon off;'",
    );

    await user.click(screen.getByRole("button", { name: /^Deploy / }));
    await waitFor(() =>
      expect(create).toHaveBeenCalledWith(
        expect.objectContaining({
          buildSourceId: "bds-image",
          dockerCommand: "nginx -g 'daemon off;'",
          startCommand: undefined,
        }),
      ),
    );
    expect(create.mock.calls[0]?.[0]).not.toHaveProperty("region");
  });

  it("shows Command for a native Build Source cron and Docker Command under Advanced for an image Build Source cron (w35/m935)", async () => {
    create.mockResolvedValue({ id: "srv-bds-cron", deployId: "dep-bds-cron" });
    const user = userEvent.setup();
    renderPage("/?type=cron_job");

    await user.click(await screen.findByRole("tab", { name: "Build source" }));
    await user.click(screen.getByRole("combobox", { name: "Build source" }));
    await user.click(await screen.findByRole("option", { name: /Mono Node/ }));
    expect(screen.getByLabelText("Command")).toHaveValue("npm start");
    expect(
      screen.getByText("The command to run periodically."),
    ).toBeInTheDocument();
    expect(screen.getByText("$")).toBeInTheDocument();

    // Switch to container Build Source: main Command disappears, Advanced offers Docker Command.
    await user.click(screen.getByRole("combobox", { name: "Build source" }));
    await user.click(
      await screen.findByRole("option", { name: /Prebuilt Nginx/ }),
    );
    expect(screen.queryByLabelText("Command")).not.toBeInTheDocument();
    expect(screen.queryByLabelText(/^Docker Command/)).not.toBeInTheDocument();

    await user.click(screen.getByRole("button", { name: /Advanced/ }));
    await user.type(screen.getByLabelText(/^Docker Command/), "date");
    await user.click(screen.getByRole("button", { name: /^Deploy / }));
    await waitFor(() =>
      expect(create).toHaveBeenCalledWith(
        expect.objectContaining({
          type: "cron_job",
          buildSourceId: "bds-image",
          dockerCommand: "date",
          command: undefined,
          startCommand: undefined,
        }),
      ),
    );
  });
});

// w3-routine/m836: Deploy was off until the form was complete, where Render's
// takes the press and marks what is missing.
describe("NewServicePage pressed with empty and wrong fields", () => {
  const deploy = () => screen.getByRole("button", { name: /^Deploy / });
  const pickBuildSource = async (user: ReturnType<typeof userEvent.setup>) => {
    buildSourcesState.sources = [
      {
        id: "bds-native",
        name: "Mono Node",
        source: "https://github.com/acme/mono",
        kind: "git",
        nativeRuntime: "node",
      },
    ];
    await user.click(await screen.findByRole("tab", { name: "Build source" }));
    await user.click(screen.getByRole("combobox", { name: "Build source" }));
    await user.click(await screen.findByRole("option", { name: /Mono Node/ }));
  };
  const sources = { repository: pickRepo, "Build Source": pickBuildSource };

  it.each([
    ["web_service", "repository", ["Name", "Build Command", "Start Command"]],
    ["web_service", "repository", ["Name", "Start Command"]],
    ["private_service", "repository", ["Name", "Start Command"]],
    ["background_worker", "repository", ["Name", "Start Command"]],
    [
      "cron_job",
      "repository",
      ["Name", "Build Command", "Schedule", "Command"],
    ],
    ["static_site", "repository", ["Name", "Publish Directory"]],
    ["web_service", "Build Source", ["Name", "Start Command"]],
    ["cron_job", "Build Source", ["Schedule", "Command"]],
  ] as const)(
    "marks a %s's from a %s: %j, then deploys it once they are filled",
    async (type, source, empty) => {
      const user = userEvent.setup();
      renderPage(`/?type=${type}`);
      await sources[source](user);
      for (const label of empty) await user.clear(screen.getByLabelText(label));
      await expectPressMarksFields({
        user,
        button: deploy,
        create,
        fields: Object.fromEntries(
          empty.map((label) => [
            label,
            {
              says: "Required",
              fill: label === "Schedule" ? "0 0 * * *" : "filled",
            },
          ]),
        ),
      });
      await user.click(deploy());
      expect(create).toHaveBeenCalledTimes(1);
      expect(create).toHaveBeenCalledWith(expect.objectContaining({ type }));
    },
  );

  // A build command is not every form's: Docker and an image have none.
  it("asks an image for its name alone", async () => {
    const user = userEvent.setup();
    renderPage();
    await user.click(
      await screen.findByRole("tab", { name: /Existing Image/i }),
    );
    await user.type(
      screen.getByPlaceholderText("docker.io/library/nginx:latest"),
      "nginx:alpine",
    );
    await user.clear(screen.getByLabelText("Name"));
    await expectPressMarksFields({
      user,
      button: deploy,
      create,
      fields: { Name: { says: "Required", fill: "web" } },
    });
  });

  it("marks Name as it is left empty, as on Render, and nothing else before the press", async () => {
    const user = userEvent.setup();
    renderPage();
    await pickRepo(user);
    const name = screen.getByLabelText("Name");
    const start = screen.getByLabelText("Start Command");
    await user.clear(start);
    await user.clear(name);
    expect(name).toHaveAttribute("aria-invalid", "false");
    await user.tab();
    expect(name).toHaveAccessibleDescription(/Required/);
    expect(start).toHaveAttribute("aria-invalid", "false");
    expect(
      screen.queryByText(/^There are errors above/),
    ).not.toBeInTheDocument();
  });

  // w3-routine/389: at the last letter the whole proposed name came back, so
  // what was typed next stood after it.
  it.each([
    "web_service",
    "private_service",
    "background_worker",
    "cron_job",
    "static_site",
  ])("leaves a %s's name empty once it is erased", async (type) => {
    const user = userEvent.setup();
    renderPage(`/?type=${type}`);
    await pickRepo(user);
    const name = screen.getByLabelText("Name");
    await user.type(name, "{Backspace}".repeat("web-frontend".length));
    expect(name).toHaveValue("");
    await user.keyboard("api");
    expect(name).toHaveValue("api");

    // Typed and then cleared in one go.
    await user.clear(name);
    expect(name).toHaveValue("");
    await user.keyboard("{Enter}");
    expect(name).toHaveAccessibleDescription(/Required/);
    expect(create).not.toHaveBeenCalled();
  });

  // The mark under Name moves the page: shown as the mouse goes down it took
  // Deploy from under the pointer (w3-routine/380).
  it("marks a name left empty only once the press that left it is over", async () => {
    const user = userEvent.setup();
    renderPage();
    await pickRepo(user);
    const name = screen.getByLabelText("Name");
    await user.clear(name);
    const elsewhere = screen.getByRole("button", { name: "Advanced" });
    await user.pointer({ keys: "[MouseLeft>]", target: elsewhere });
    expect(name).not.toHaveFocus();
    expect(name).toHaveAttribute("aria-invalid", "false");
    await user.pointer({ keys: "[/MouseLeft]", target: elsewhere });
    expect(elsewhere).toHaveAttribute("aria-expanded", "true");
    expect(name).toHaveAttribute("aria-invalid", "true");
  });

  it("starts afresh with another source", async () => {
    const user = userEvent.setup();
    renderPage();
    await pickRepo(user);
    await user.clear(screen.getByLabelText("Start Command"));
    await user.click(deploy());
    expect(screen.getByText(/^There are errors above/)).toBeInTheDocument();

    await user.click(screen.getByRole("button", { name: "Change source" }));
    await user.click(screen.getByRole("tab", { name: /Public Git URL/i }));
    await user.type(
      screen.getByPlaceholderText("https://github.com/you/your-repo"),
      "https://github.com/acme-corp/api",
    );
    await user.clear(screen.getByLabelText("Start Command"));
    expect(
      screen.queryByText(/^There are errors above/),
    ).not.toBeInTheDocument();
    expect(screen.queryByText("Required")).not.toBeInTheDocument();
  });

  it.each([
    [true, "Loading plans…"],
    [false, "Plans aren't available right now."],
  ])("holds Deploy without a plan (loading: %s)", async (loading, reason) => {
    instanceTypesState.instanceTypes = [];
    instanceTypesState.loading = loading;
    const user = userEvent.setup();
    renderPage();
    await pickRepo(user);
    await user.clear(screen.getByLabelText("Start Command"));
    await user.keyboard("{Enter}");
    expect(deploy()).toBeDisabled();
    expect(deploy()).toHaveAccessibleDescription(reason);
    expect(screen.queryByText("Required")).not.toBeInTheDocument();
    expect(
      screen.queryByText(/^There are errors above/),
    ).not.toBeInTheDocument();
  });
});

// w4/m651: Render's Advanced card sets a Health Check Path and a Pre-Deploy
// Command at create, so the first deploy is health-gated and runs the command
// (docs/render-artifacts/new-service-wizard.md § The Advanced section).
describe("NewServicePage Advanced: Health Check Path and Pre-Deploy Command (w4/m651)", () => {
  const healthCheck = () => screen.queryByLabelText("Health Check Path");
  const preDeploy = () => screen.queryByLabelText("Pre-Deploy Command");

  it.each([
    ["web_service", true, true],
    ["private_service", false, true],
    ["background_worker", false, true],
    ["cron_job", false, false],
    ["static_site", false, false],
  ] as const)(
    "a %s shows Health Check Path: %s, Pre-Deploy Command: %s",
    async (type, showsHealthCheck, showsPreDeploy) => {
      const user = userEvent.setup();
      renderPage(`/?type=${type}`);
      await pickRepo(user);
      await openAdvanced(user);
      expect(healthCheck() !== null).toBe(showsHealthCheck);
      expect(preDeploy() !== null).toBe(showsPreDeploy);
    },
  );

  // Render's create form draws the same GatedInput as Settings (w1/285): the
  // field locked, with Render's sentence as its lock's tooltip and no note.
  it("locks Pre-Deploy Command on Free with Render's tooltip, and enables it on a paid plan", async () => {
    const user = userEvent.setup();
    renderPage();
    await pickRepo(user);
    await openAdvanced(user);
    // A web service opens on the first tier, Free.
    expect(preDeploy()).toBeDisabled();
    const lock = screen.getByRole("button", { name: "Gated feature" });
    expect(lock.closest("[data-gated-input]")).toContainElement(preDeploy());
    expect(
      screen.queryByText(
        "Pre-Deploy Command is available for paid instances only.",
      ),
    ).not.toBeInTheDocument();
    lock.focus();
    expect(await screen.findByRole("tooltip")).toHaveTextContent(
      "Pre-Deploy Command is available for paid instances only.",
    );

    await user.click(screen.getByRole("radio", { name: /Starter/i }));
    expect(preDeploy()).toBeEnabled();
    expect(
      screen.queryByRole("button", { name: "Gated feature" }),
    ).not.toBeInTheDocument();
  });

  it("creates a paid web service with both, in one create", async () => {
    const user = userEvent.setup();
    renderPage();
    await pickRepo(user);
    await user.click(screen.getByRole("radio", { name: /Starter/i }));
    await openAdvanced(user);
    await user.type(healthCheck()!, "/healthz");
    await user.type(preDeploy()!, "npm run migrate");
    await user.click(screen.getByRole("button", { name: /^Deploy / }));

    expect(create).toHaveBeenCalledTimes(1);
    expect(create).toHaveBeenCalledWith(
      expect.objectContaining({
        type: "web_service",
        plan: "starter",
        healthCheckPath: "/healthz",
        preDeployCommand: "npm run migrate",
      }),
    );
  });

  it("drops what no longer applies when the plan or the type changes", async () => {
    const user = userEvent.setup();
    const { router } = renderPage();
    await pickRepo(user);
    await user.click(screen.getByRole("radio", { name: /Starter/i }));
    await openAdvanced(user);
    await user.type(healthCheck()!, "/healthz");
    await user.type(preDeploy()!, "npm run migrate");

    // Free: the command is not shown and not sent. (A refused create keeps
    // the page, so the draft can be followed further.)
    await user.click(screen.getByRole("radio", { name: /Free/i }));
    expect(preDeploy()).toHaveValue("");
    create.mockResolvedValueOnce(null);
    await user.click(screen.getByRole("button", { name: /^Deploy / }));
    expect(create).toHaveBeenLastCalledWith(
      expect.objectContaining({
        healthCheckPath: "/healthz",
        preDeployCommand: undefined,
      }),
    );

    // A background worker has no HTTP check.
    await chooseType(router, "background_worker");
    expect(healthCheck()).not.toBeInTheDocument();
    expect(preDeploy()).toHaveValue("npm run migrate");
    await user.click(screen.getByRole("button", { name: /^Deploy / }));
    expect(create).toHaveBeenLastCalledWith(
      expect.objectContaining({
        type: "background_worker",
        healthCheckPath: undefined,
        preDeployCommand: "npm run migrate",
      }),
    );
  });

  it("marks a Health Check Path without a leading / with Settings' message, and deploys without it", async () => {
    const user = userEvent.setup();
    renderPage();
    await pickRepo(user);
    await openAdvanced(user);
    await user.type(healthCheck()!, "healthz");

    expect(
      screen.getByText("Must start with /, or be empty for a port-only check"),
    ).toBeInTheDocument();
    expect(healthCheck()).toHaveAttribute("aria-invalid", "true");
    await user.click(screen.getByRole("button", { name: /^Deploy / }));
    expect(healthCheck()).toHaveFocus();
    expect(create).not.toHaveBeenCalled();

    await user.type(healthCheck()!, "{Home}/");
    await user.click(screen.getByRole("button", { name: /^Deploy / }));
    expect(create).toHaveBeenCalledWith(
      expect.objectContaining({ healthCheckPath: "/healthz" }),
    );
  });

  it("keeps Advanced open while its Health Check Path is invalid", async () => {
    const user = userEvent.setup();
    renderPage();
    await pickRepo(user);
    await openAdvanced(user);
    await user.type(healthCheck()!, "healthz");
    await user.click(screen.getByRole("button", { name: "Advanced" }));
    expect(healthCheck()).toBeInTheDocument();
  });

  it("offers both on an Existing Image web service", async () => {
    const user = userEvent.setup();
    renderPage();
    await user.click(
      await screen.findByRole("tab", { name: /Existing Image/i }),
    );
    await user.type(
      screen.getByPlaceholderText("docker.io/library/nginx:latest"),
      "nginx:alpine",
    );
    await user.click(screen.getByRole("radio", { name: /Starter/i }));
    await openAdvanced(user);
    await user.type(healthCheck()!, "/");
    await user.type(preDeploy()!, "nginx -t");
    await user.click(screen.getByRole("button", { name: /^Deploy / }));
    expect(create).toHaveBeenCalledWith(
      expect.objectContaining({
        image: "nginx:alpine",
        healthCheckPath: "/",
        preDeployCommand: "nginx -t",
      }),
    );
  });
});

// w4/m651 t004: the rest of Render's Advanced card — Docker Build Context
// Directory for a Docker build, Build Filters for every repository-backed type.
describe("NewServicePage Advanced: Docker Build Context Directory and Build Filters (w4/m651)", () => {
  it("submits a Docker build's context, beside its Dockerfile Path, in Render's order", async () => {
    const user = userEvent.setup();
    renderPage();
    await pickRepo(user);
    await user.click(screen.getByRole("combobox", { name: /Runtime/i }));
    await user.click(screen.getByRole("option", { name: "Docker" }));
    await openAdvanced(user);

    const labels = [
      "Registry Credential",
      "Docker Build Context Directory",
      "Dockerfile Path",
      "Docker Command",
    ].map((label) => screen.getByLabelText(label));
    for (let i = 1; i < labels.length; i++) {
      expect(
        labels[i - 1].compareDocumentPosition(labels[i]) &
          Node.DOCUMENT_POSITION_FOLLOWING,
      ).toBeTruthy();
    }
    await user.type(
      screen.getByLabelText("Docker Build Context Directory"),
      "server",
    );
    await user.click(screen.getByRole("button", { name: /^Deploy / }));
    expect(create).toHaveBeenCalledWith(
      expect.objectContaining({ runtime: "docker", dockerContext: "server" }),
    );
  });

  it("deploys no build context that leaves the repository", async () => {
    const user = userEvent.setup();
    renderPage();
    await pickRepo(user);
    await user.click(screen.getByRole("combobox", { name: /Runtime/i }));
    await user.click(screen.getByRole("option", { name: "Docker" }));
    await openAdvanced(user);
    await user.type(
      screen.getByLabelText("Docker Build Context Directory"),
      "../shared",
    );
    const context = screen.getByLabelText("Docker Build Context Directory");
    expect(context).toHaveAttribute("aria-invalid", "true");
    await user.click(screen.getByRole("button", { name: /^Deploy / }));
    expect(context).toHaveFocus();
    expect(create).not.toHaveBeenCalled();
  });

  it("offers no build context to a native build", async () => {
    const user = userEvent.setup();
    renderPage();
    await pickRepo(user);
    await openAdvanced(user);
    expect(
      screen.queryByLabelText("Docker Build Context Directory"),
    ).not.toBeInTheDocument();
  });

  it.each(["web_service", "private_service", "background_worker", "cron_job"])(
    "sets a %s's Build Filters at create",
    async (type) => {
      const user = userEvent.setup();
      renderPage(`/?type=${type}`);
      await pickRepo(user);
      if (type === "cron_job") {
        await user.type(screen.getByLabelText("Command"), "node job.js");
      }
      await openAdvanced(user);
      await user.click(
        screen.getByRole("button", { name: /Add included path/ }),
      );
      await user.type(
        screen.getByRole("textbox", { name: "Included Paths" }),
        "src/**",
      );
      await user.click(screen.getByRole("button", { name: /^Deploy / }));
      expect(create).toHaveBeenCalledWith(
        expect.objectContaining({
          buildFilter: { paths: ["src/**"], ignoredPaths: [] },
        }),
      );
    },
  );

  it("offers no Build Filters to an Existing Image service", async () => {
    const user = userEvent.setup();
    renderPage();
    await user.click(
      await screen.findByRole("tab", { name: /Existing Image/i }),
    );
    await user.type(
      screen.getByPlaceholderText("docker.io/library/nginx:latest"),
      "nginx:alpine",
    );
    await openAdvanced(user);
    expect(
      screen.queryByRole("button", { name: /Add included path/ }),
    ).not.toBeInTheDocument();
  });
});

// w4/m652: Render's Advanced card attaches a disk at create, so the first
// deploy mounts it (docs/render-artifacts/new-service-wizard.md § The
// Advanced section): shown for a paid web service, private service or
// background worker, and dropped when the service stops qualifying.
describe("NewServicePage Advanced: Disk (w4/m652)", () => {
  const addDisk = () => screen.queryByRole("button", { name: "Add Disk" });
  const mountPath = () => screen.queryByLabelText("Mount path");
  const deploy = () => screen.getByRole("button", { name: /^Deploy / });

  it.each([
    ["web_service", true],
    ["private_service", true],
    ["background_worker", true],
    ["cron_job", false],
    ["static_site", false],
  ] as const)("a paid %s offers Add Disk: %s", async (type, offered) => {
    const user = userEvent.setup();
    renderPage(`/?type=${type}`);
    await pickRepo(user);
    // A web service opens on Free; the paid-only types open on Starter, and
    // a static site has no plan.
    if (type === "web_service") {
      await user.click(screen.getByRole("radio", { name: /Starter/i }));
    }
    await openAdvanced(user);
    expect(addDisk() !== null).toBe(offered);
  });

  it("offers no disk on Free, the plan a web service opens on", async () => {
    const user = userEvent.setup();
    renderPage();
    await pickRepo(user);
    await openAdvanced(user);
    expect(addDisk()).not.toBeInTheDocument();
    await user.click(screen.getByRole("radio", { name: /Starter/i }));
    expect(addDisk()).toBeInTheDocument();
  });

  it("creates a paid web service with its disk, in one create", async () => {
    const user = userEvent.setup();
    renderPage();
    await pickRepo(user);
    await user.click(screen.getByRole("radio", { name: /Starter/i }));
    await openAdvanced(user);
    await user.click(addDisk()!);

    // The Disk tab's notes, and focus on the field that replaced the button.
    expect(
      screen.getByText(
        "Attaching a disk disables zero-downtime deploys for the service.",
      ),
    ).toBeInTheDocument();
    expect(
      screen.getByText(
        "Services with an attached disk can't scale to multiple instances.",
      ),
    ).toBeInTheDocument();
    expect(mountPath()).toHaveFocus();
    await user.type(mountPath()!, "/var/data");
    await user.click(screen.getByRole("button", { name: "5 GB" }));
    expect(screen.getByLabelText("Size")).toHaveValue(5);
    await user.click(deploy());

    expect(create).toHaveBeenCalledTimes(1);
    expect(create).toHaveBeenCalledWith(
      expect.objectContaining({
        type: "web_service",
        plan: "starter",
        disk: { name: "disk", mountPath: "/var/data", sizeGB: 5 },
      }),
    );
  });

  it("marks a disk's empty mount path once Deploy was pressed, and one bex-api refuses as it is typed", async () => {
    const user = userEvent.setup();
    renderPage("/?type=background_worker");
    await pickRepo(user);
    await openAdvanced(user);
    await user.click(addDisk()!);

    // Required, but not marked red the moment Add Disk is pressed.
    expect(mountPath()).toHaveAttribute("aria-invalid", "false");
    await expectPressMarksFields({
      user,
      button: deploy,
      create,
      fields: {
        "Mount path": { says: "Mount path is required", fill: "/var/data" },
      },
    });

    await user.clear(mountPath()!);
    await user.type(mountPath()!, "var/data");
    expect(
      screen.getByText("The mount path must be absolute (start with /)."),
    ).toBeInTheDocument();
    expect(mountPath()).toHaveAttribute("aria-invalid", "true");
    await user.type(mountPath()!, "{Home}/");
    expect(mountPath()).toHaveAttribute("aria-invalid", "false");

    const size = screen.getByLabelText("Size");
    await user.clear(size);
    expect(
      screen.getByText("Enter a whole number of GB from 1 to 1000."),
    ).toBeInTheDocument();
    // Past Render's 1 TB cap the field sends the user to support (w4/732).
    await user.type(size, "1001");
    expect(
      screen.getByText(/For sizes larger than 1 TB, please/),
    ).toHaveTextContent("For sizes larger than 1 TB, please contact support.");
    expect(
      screen.getByRole("link", { name: "contact support" }),
    ).toHaveAttribute("href", "mailto:support@bex.co");
    expect(size).toHaveAttribute("max", "1000");
    await user.clear(mountPath()!);
    await expectPressMarksFields({
      user,
      button: deploy,
      create,
      fields: {
        "Mount path": { says: "Mount path is required", fill: "/var/data" },
        Size: { says: "For sizes larger than 1 TB", fill: "20" },
      },
    });
    await user.click(deploy());
    expect(create).toHaveBeenCalledWith(
      expect.objectContaining({
        type: "background_worker",
        disk: { name: "disk", mountPath: "/var/data", sizeGB: 20 },
      }),
    );
  });

  // A fault folded away is one the press would never show.
  it("opens Advanced for an empty mount path, goes to it, and leaves the card open once it is right", async () => {
    const user = userEvent.setup();
    renderPage("/?type=private_service");
    await pickRepo(user);
    await openAdvanced(user);
    await user.click(addDisk()!);
    await user.click(screen.getByRole("button", { name: "Advanced" }));
    expect(mountPath()).not.toBeInTheDocument();
    await expectPressMarksFields({
      user,
      button: deploy,
      create,
      fields: {
        "Mount path": { says: "Mount path is required", fill: "/var/data" },
      },
      from: "Name",
    });
    expect(mountPath()).toHaveFocus();
  });

  it("sends no disk once it is removed", async () => {
    const user = userEvent.setup();
    renderPage("/?type=private_service");
    await pickRepo(user);
    await openAdvanced(user);
    await user.click(addDisk()!);
    await user.type(mountPath()!, "/var/data");
    await user.click(screen.getByRole("button", { name: "Remove disk" }));

    expect(mountPath()).not.toBeInTheDocument();
    expect(addDisk()).toHaveFocus();
    await user.click(deploy());
    expect(create).toHaveBeenCalledWith(
      expect.objectContaining({ type: "private_service", disk: undefined }),
    );
  });

  it("drops the drafted disk when Free or a cron job is chosen, as Render's form does", async () => {
    const user = userEvent.setup();
    const { router } = renderPage();
    await pickRepo(user);
    await user.click(screen.getByRole("radio", { name: /Starter/i }));
    await openAdvanced(user);
    await user.click(addDisk()!);
    await user.type(mountPath()!, "/var/data");

    // Free: the disk is gone, and a paid plan offers Add Disk afresh.
    await user.click(screen.getByRole("radio", { name: /Free/i }));
    expect(addDisk()).not.toBeInTheDocument();
    expect(mountPath()).not.toBeInTheDocument();
    await user.click(screen.getByRole("radio", { name: /Starter/i }));
    expect(addDisk()).toBeInTheDocument();
    expect(mountPath()).not.toBeInTheDocument();
    create.mockResolvedValueOnce(null);
    await user.click(deploy());
    expect(create).toHaveBeenLastCalledWith(
      expect.objectContaining({ plan: "starter", disk: undefined }),
    );

    // A cron job drops it too.
    await user.click(addDisk()!);
    await user.type(mountPath()!, "/var/data");
    await chooseType(router, "cron_job");
    expect(addDisk()).not.toBeInTheDocument();
    await chooseType(router, "web_service");
    expect(mountPath()).not.toBeInTheDocument();
  });
});

describe("NewServicePage Advanced: Linked Environment Groups (w4/731)", () => {
  const group = (
    id: string,
    name: string,
    environmentId: string | null,
  ): EnvGroupView => ({
    id,
    name,
    ownerId: "tea-1",
    environmentId,
    createdAt: null,
    updatedAt: null,
    revision: null,
    availability: null,
    serviceLinks: [],
    envVarKeys: ["KEY"],
    secretFileNames: [],
  });
  const SHARED = group("evg-shared", "shared", null);
  const ANALYTICS = group("evg-analytics", "analytics", null);
  const PROD = group("evg-prod", "prod-secrets", "env-production");
  const STAGING = group("evg-staging", "staging-secrets", "env-staging");
  const heading = () => screen.queryByText("Linked Environment Groups");
  const addPicker = () =>
    screen.getByRole("combobox", { name: "Link an environment group" });
  const optionNames = () =>
    screen.getAllByRole("option").map((option) => option.textContent);

  it("is absent while the workspace has no group the service can link", async () => {
    envGroupsState.groups = [STAGING];
    const user = userEvent.setup();
    renderPage("/?projectId=prj-platform&environmentId=env-production");
    await pickRepo(user);
    await openAdvanced(user);
    expect(screen.getByText("Secret Files")).toBeInTheDocument();
    expect(heading()).not.toBeInTheDocument();
  });

  it("offers the workspace's groups by name, then the Environment's, never another Environment's", async () => {
    envGroupsState.groups = [STAGING, PROD, SHARED, ANALYTICS];
    const user = userEvent.setup();
    renderPage("/?projectId=prj-platform&environmentId=env-production");
    await pickRepo(user);
    await openAdvanced(user);
    expect(heading()).toBeInTheDocument();
    expect(
      screen.getByText(
        "Environment groups are collections of environment variables and secret files that you can share across multiple services.",
      ),
    ).toBeInTheDocument();
    expect(addPicker()).toHaveTextContent("Select an environment group…");
    await user.click(addPicker());
    expect(optionNames()).toEqual(["analytics", "shared", "prod-secrets"]);
    // Opening a picker re-reads the groups, as Render's does.
    expect(refetchEnvGroups).toHaveBeenCalled();
  });

  it("offers a service in no Environment the workspace's groups only", async () => {
    envGroupsState.groups = [PROD, SHARED];
    const user = userEvent.setup();
    renderPage();
    await pickRepo(user);
    await openAdvanced(user);
    await user.click(addPicker());
    expect(optionNames()).toEqual(["shared"]);
  });

  it("links the chosen groups at create, in the order chosen, and Unlink drops one", async () => {
    envGroupsState.groups = [SHARED, ANALYTICS, PROD];
    const user = userEvent.setup();
    renderPage("/?projectId=prj-platform&environmentId=env-production");
    await pickRepo(user);
    await openAdvanced(user);
    await user.click(addPicker());
    await user.click(screen.getByRole("option", { name: "prod-secrets" }));
    await user.click(addPicker());
    // A group another row holds is not offered again.
    expect(optionNames()).toEqual(["analytics", "shared"]);
    await user.click(screen.getByRole("option", { name: "shared" }));
    await user.click(addPicker());
    await user.click(screen.getByRole("option", { name: "analytics" }));
    // Every group is linked, so no empty picker is left.
    expect(
      screen.queryByRole("combobox", { name: "Link an environment group" }),
    ).not.toBeInTheDocument();
    expect(
      screen.getByRole("combobox", { name: "Linked environment group 1" }),
    ).toHaveTextContent("prod-secrets");

    await user.click(screen.getByRole("button", { name: "Unlink shared" }));
    expect(screen.queryByRole("button", { name: "Unlink shared" })).toBeNull();
    // Focus moves to the picker that offers it again.
    expect(addPicker()).toHaveFocus();
    await user.click(screen.getByRole("button", { name: /^Deploy / }));

    expect(create).toHaveBeenCalledTimes(1);
    expect(create).toHaveBeenCalledWith(
      expect.objectContaining({
        environmentId: "env-production",
        envGroups: ["evg-prod", "evg-analytics"],
      }),
    );
  });

  it("drops a chosen group the new Environment cannot link", async () => {
    envGroupsState.groups = [SHARED, PROD];
    const user = userEvent.setup();
    renderPage("/?projectId=prj-platform&environmentId=env-production");
    await pickRepo(user);
    await openAdvanced(user);
    await user.click(addPicker());
    await user.click(screen.getByRole("option", { name: "prod-secrets" }));
    await user.click(addPicker());
    await user.click(screen.getByRole("option", { name: "shared" }));

    await user.click(screen.getByRole("combobox", { name: "Environment" }));
    await user.click(screen.getByRole("option", { name: "No environment" }));
    expect(
      screen.queryByRole("button", { name: "Unlink prod-secrets" }),
    ).toBeNull();
    expect(
      screen.getByRole("button", { name: "Unlink shared" }),
    ).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: /^Deploy / }));
    expect(create).toHaveBeenCalledWith(
      expect.objectContaining({ envGroups: ["evg-shared"] }),
    );
  });

  it("sends no envGroups when none is linked", async () => {
    envGroupsState.groups = [SHARED];
    const user = userEvent.setup();
    renderPage();
    await pickRepo(user);
    await user.click(screen.getByRole("button", { name: /^Deploy / }));
    expect(create).toHaveBeenCalledWith(
      expect.not.objectContaining({ envGroups: expect.anything() }),
    );
  });
});

// w4/m727: Render's web service plan picker notes what Free means while Free
// is the selected plan, one-off jobs named (w6/m999). A web service opens on Free, so the note is there while the catalog
// first loads too; a paid plan or a paid-only type has none.
describe("NewServicePage's Free note (w4/m727)", () => {
  const NOTE =
    "Free instances spin down after periods of inactivity. They do not support SSH access, scaling, one-off jobs, or persistent disks.";

  it("shows before the plan rows while Free is selected", async () => {
    const user = userEvent.setup();
    renderPage();
    await pickRepo(user);
    const note = await screen.findByText(NOTE);
    const free = await screen.findByRole("radio", { name: /^Free/i });
    expect(
      note.compareDocumentPosition(free) & Node.DOCUMENT_POSITION_FOLLOWING,
    ).toBe(Node.DOCUMENT_POSITION_FOLLOWING);

    await user.click(screen.getByRole("radio", { name: /Starter/i }));
    expect(screen.queryByText(NOTE)).toBeNull();
    await user.click(screen.getByRole("radio", { name: /^Free/i }));
    expect(screen.getByText(NOTE)).toBeInTheDocument();
  });

  it.each([
    ["web_service", true],
    ["background_worker", false],
  ])("a %s's loading plan region carries it: %s", async (type, shown) => {
    instanceTypesState.instanceTypes = [];
    instanceTypesState.loading = true;
    const user = userEvent.setup();
    renderPage(`/?type=${type}`);
    await pickRepo(user);
    await screen.findByText("Compute Plan");
    expect(screen.queryByText(NOTE) !== null).toBe(shown);
  });

  it("is absent for a paid-only type, which opens on Starter", async () => {
    const user = userEvent.setup();
    renderPage("/?type=private_service");
    await pickRepo(user);
    await screen.findByRole("radio", { name: /Starter/i });
    expect(screen.queryByText(NOTE)).toBeNull();
  });
});

// w3-routine/351: Enter did nothing here, where Render's form submits.
describe("NewServicePage's Enter", () => {
  const deploy = () => screen.getByRole("button", { name: /^Deploy / });

  it("deploys one service from Name, and none while the name is taken", async () => {
    const next = held<void>();
    opening = next.promise;
    const user = userEvent.setup();
    const { router } = renderPage();
    await pickRepo(user);
    const name = screen.getByLabelText("Name");
    nameAvailabilityState.taken = true;
    await user.type(name, "s{Enter}");
    expect(name).toHaveAttribute("aria-invalid", "true");
    expect(create).not.toHaveBeenCalled();

    nameAvailabilityState.taken = false;
    await user.type(name, "2");
    await expectEnterCreatesOnce({
      user,
      field: name,
      create,
      created: { id: "srv-1", deployId: "dep-1" },
    });
    next.release();
    await waitFor(() =>
      expect(router.state.location.pathname).toContain("srv-1/deploys/dep-1"),
    );
  });

  it("deploys from a command, whose Enter has no line to break", async () => {
    const user = userEvent.setup();
    renderPage();
    await pickRepo(user);
    await user.type(screen.getByLabelText(/^Start Command/), "{Enter}");
    await waitFor(() => expect(create).toHaveBeenCalledTimes(1));
  });

  it("stays in the source and in the lists being filled in", async () => {
    const user = userEvent.setup();
    renderPage();
    await pickRepo(user);
    await user.type(screen.getByLabelText("Variable 1 key"), "A{Enter}");
    await openAdvanced(user);
    await user.click(screen.getByRole("button", { name: "Add included path" }));
    await user.type(
      screen.getByRole("textbox", { name: "Included Paths" }),
      "src/**{Enter}",
    );
    await user.click(screen.getByRole("button", { name: "Add Secret File" }));
    await user.type(
      screen.getByLabelText("File name for secret file 1"),
      ".env{Enter}",
    );
    await user.click(screen.getByRole("button", { name: "Change source" }));
    await user.type(
      screen.getByRole("textbox", { name: /Search repositories/ }),
      "web{Enter}",
    );
    expect(deploy()).toBeEnabled();

    await user.click(screen.getByRole("tab", { name: /Existing Image/i }));
    await user.type(
      screen.getByPlaceholderText("docker.io/library/nginx:latest"),
      "nginx:1.27{Enter}",
    );
    expect(deploy()).toBeEnabled();
    expect(create).not.toHaveBeenCalled();
  });

  it("adds a credential from its dialog, and deploys nothing", async () => {
    const user = userEvent.setup();
    renderPage();
    await pickRepo(user);
    await user.click(screen.getByRole("combobox", { name: /Runtime/i }));
    await user.click(screen.getByRole("option", { name: "Docker" }));
    await openAdvanced(user);
    await user.click(
      screen.getByRole("combobox", { name: /Registry credential/i }),
    );
    await user.click(screen.getByRole("option", { name: "Add credential" }));
    const dialog = within(await screen.findByRole("dialog"));
    await user.type(dialog.getByLabelText("Name"), "GHCR");
    await user.click(dialog.getByRole("combobox", { name: "Registry" }));
    await user.click(await screen.findByRole("option", { name: "GitHub" }));
    await user.type(dialog.getByLabelText("Username"), "robot");
    await user.type(
      dialog.getByLabelText("Personal Access Token"),
      "token{Enter}",
    );
    expect(createRegistryCredential).toHaveBeenCalledTimes(1);
    expect(deploy()).toBeEnabled();
    expect(create).not.toHaveBeenCalled();
  });
});
