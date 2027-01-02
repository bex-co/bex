import { beforeEach, describe, expect, it, vi } from "vitest";
import { act, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { createContext, useContext } from "react";
import { ApolloClient, ApolloLink, InMemoryCache } from "@apollo/client";
import { ApolloProvider } from "@apollo/client/react";
import {
  RouterProvider,
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
} from "@tanstack/react-router";
import { ROUTE_SKELETON_MANIFEST } from "@/common/lib/route-skeleton-manifest";
import { mockCapabilities } from "@/test/mocks/capabilities";
import { expectEnterCreatesOnce, held } from "@/test/enter-creates-once";
import { expectPressMarksFields } from "@/test/press-marks-fields";
import { holdRepoRuntimes } from "@/test/repo-runtimes";
import type { Capabilities } from "@/features/capabilities/hooks/use-capabilities";
import type { BuildSourcePartiallyLinked } from "@/features/build-sources/types";
import type { RepoView } from "@/features/services/hooks/use-repos";
import { CreateBuildSourcePage } from "../create-build-source-page";
import { CREATE_FIELD_GRID_CLASS } from "@/common/components/create-form";
import { useCachedGitConnected } from "@/features/git/hooks/use-cached-git-connected";
import { useCachedLinkableServices } from "@/features/build-sources/hooks/use-cached-linkable-services";
import { CreateBuildSourceRouteSkeleton } from "../build-source-skeletons";
import {
  answerDefaultDataCenter,
  expectDataCenterRowAndNoRegion,
} from "@/test/mocks/data-center";

// The page's own reads are mocked below; its Data center row reads bex-api's
// DefaultDataCenter answer from the cache (w10/m1021).
const client = new ApolloClient({
  link: ApolloLink.empty(),
  cache: new InMemoryCache(),
});
answerDefaultDataCenter(client);

// A create row's grid, as a selector (its `@2xl:` column template escaped).
const ROW_CLASS = CSS.escape(CREATE_FIELD_GRID_CLASS.split(" ").at(-1) ?? "");

const mockCreate = vi.fn();
const mockClearNameTaken = vi.fn();
const mockClearPartiallyLinked = vi.fn();
const createHookState = vi.hoisted(() => ({
  busy: false,
  nameTaken: false,
  partiallyLinked: null as BuildSourcePartiallyLinked | null,
}));
const capabilitiesState = vi.hoisted(() => ({
  canCreate: true,
  loaded: true,
}));
const CapabilityOverrides = createContext<Partial<Capabilities>>({});
const projectsState = vi.hoisted(() => ({
  projects: [{ id: "prj-1", name: "Core" }],
}));
const servicesState = vi.hoisted(() => ({
  services: [
    {
      id: "srv-web",
      name: "api-web",
      type: "web_service",
      dataCenter: { id: "fsn1", name: "Falkenstein, Germany" },
    },
    {
      id: "srv-worker",
      name: "jobs-worker",
      type: "background_worker",
      dataCenter: { id: "fsn1", name: "Falkenstein, Germany" },
    },
    {
      id: "srv-static",
      name: "marketing-docs",
      type: "static_site",
      dataCenter: { id: "fsn1", name: "Falkenstein, Germany" },
    },
  ],
}));
const envGroupsState = vi.hoisted(() => ({
  groups: [
    { id: "evg-ws", name: "shared-build-env", environmentId: null },
    { id: "evg-env", name: "prod-only-env", environmentId: "evm-prod" },
  ],
}));

vi.mock("@/features/build-sources/hooks/use-create-build-source", () => ({
  useCreateBuildSource: () => ({
    create: mockCreate,
    busy: createHookState.busy,
    nameTaken: createHookState.nameTaken,
    clearNameTaken: mockClearNameTaken,
    refusedRepo: null,
    partiallyLinked: createHookState.partiallyLinked,
    clearPartiallyLinked: mockClearPartiallyLinked,
  }),
}));
vi.mock("@/features/capabilities/hooks/use-capabilities", () => ({
  useCapabilities: () =>
    mockCapabilities({
      ...capabilitiesState,
      ...useContext(CapabilityOverrides),
    }),
}));
vi.mock("@/features/projects/hooks/use-projects", () => ({
  useProjects: () => ({ projects: projectsState.projects, loading: false }),
}));
vi.mock("@/features/services/hooks/use-services", () => ({
  useServices: () => ({ services: servicesState.services, loading: false }),
}));
vi.mock("@/features/env-groups/hooks/use-env-groups", () => ({
  useEnvGroups: () => ({ groups: envGroupsState.groups, loading: false }),
}));
// Render's branch lookup before a create (w2/m863): a repository bex cannot
// read unless a test answers otherwise.
const branchLookup = vi.hoisted(() => ({
  checkBranch: vi.fn(
    async (
      _repo: string,
      _branch: string,
    ): Promise<{ status: string; name?: string }> => ({ status: "unchecked" }),
  ),
}));
vi.mock("@/features/git/hooks/use-branch-lookup", () => ({
  useBranchLookup: () => ({
    checkBranch: branchLookup.checkBranch,
    refBranch: async () => null,
  }),
}));
const gitHubState = vi.hoisted(() => ({
  connected: false,
  repos: [] as RepoView[],
}));
vi.mock("@/features/services/hooks/use-repos", () => ({
  useRepos: () => ({
    repos: gitHubState.repos,
    loading: false,
    error: undefined,
    refetch: vi.fn(),
  }),
}));
vi.mock("@/features/git/hooks/use-git-connection", () => ({
  useGitConnection: () => ({
    connection: { connected: gitHubState.connected },
    loading: false,
    refetch: vi.fn(),
  }),
  useGitConnections: () => ({
    connections: [],
    connected: gitHubState.connected,
    loading: false,
    error: undefined,
    refetch: vi.fn(),
  }),
}));
vi.mock("@/features/git/hooks/use-disconnect-git", () => ({
  useDisconnectGit: () => ({ disconnect: vi.fn(), busy: false }),
}));
vi.mock("@/features/git/hooks/use-on-git-connections-change", () => ({
  useOnGitConnectionsChange: () => undefined,
}));
vi.mock("@/features/git/hooks/use-connect-git", () => ({
  useConnectGitAccount: () => ({ connect: vi.fn(), busy: false }),
}));
vi.mock(
  "@/features/registry-credentials/hooks/use-registry-credentials",
  () => ({
    useRegistryCredentials: () => ({
      credentials: [{ id: "rgc-1", name: "ghcr", host: "ghcr.io" }],
      loading: false,
      error: undefined,
    }),
  }),
);
vi.mock("@/features/workspaces/context/hooks", () => ({
  useWorkspace: () => ({ currentWorkspaceId: "tea-1" }),
}));
vi.mock("@/common/components/dashboard-layout", () => ({
  DashboardLayout: ({ children }: { children: React.ReactNode }) => (
    <div>{children}</div>
  ),
}));

/** Holds the new Build Source's page while it loads. */
let opening: Promise<void> | undefined;

function renderWizard(ui: React.ReactNode) {
  const rootRoute = createRootRoute();
  const routes = [
    createRoute({
      getParentRoute: () => rootRoute,
      path: "/build-sources",
      component: () => <div data-testid="build-sources-list-dest" />,
    }),
    createRoute({
      getParentRoute: () => rootRoute,
      path: "/build-sources/$buildSourceId",
      loader: () => opening,
      component: () => <div data-testid="build-source-detail-dest" />,
    }),
    createRoute({
      getParentRoute: () => rootRoute,
      path: "/build-sources/new",
      component: () => <>{ui}</>,
    }),
    createRoute({
      getParentRoute: () => rootRoute,
      path: "/workspace/settings",
      component: () => null,
    }),
  ];
  const router = createRouter({
    routeTree: rootRoute.addChildren(routes),
    history: createMemoryHistory({ initialEntries: ["/build-sources/new"] }),
    context: { client: {} as never, session: null },
  });
  const page = (capabilities: Partial<Capabilities>) => (
    <ApolloProvider client={client}>
      <CapabilityOverrides.Provider value={capabilities}>
        <RouterProvider router={router} />
      </CapabilityOverrides.Provider>
    </ApolloProvider>
  );
  const view = render(page({}));
  return {
    ...view,
    router,
    setCapabilities(next: Partial<Capabilities>) {
      view.rerender(page(next));
    },
  };
}

beforeEach(() => {
  opening = undefined;
  vi.clearAllMocks();
  client.setLink(ApolloLink.empty());
  createHookState.busy = false;
  createHookState.nameTaken = false;
  createHookState.partiallyLinked = null;
  capabilitiesState.canCreate = true;
  capabilitiesState.loaded = true;
  gitHubState.connected = false;
  gitHubState.repos = [];
});

describe("CreateBuildSourcePage", () => {
  it("submits a Git native build source with workspace env group and linked service, excluding static sites and env-scoped groups", async () => {
    mockCreate.mockResolvedValue({ id: "bds-new", name: "my-api" });
    const user = userEvent.setup();
    const { router } = renderWizard(
      <CreateBuildSourcePage initialProjectId="prj-1" />,
    );

    await screen.findByRole("heading", { name: "New Build Source" });

    // Static sites must be excluded from linkable services.
    expect(screen.getByText("api-web")).toBeInTheDocument();
    expect(screen.getByText("jobs-worker")).toBeInTheDocument();
    expect(screen.queryByText("marketing-docs")).not.toBeInTheDocument();

    // Switch to Public Git Repository tab and enter repo URL.
    await user.click(screen.getByRole("tab", { name: /Public Git/i }));
    await user.type(
      screen.getByLabelText("Repository URL"),
      "https://github.com/acme/my-api",
    );

    // Name auto-fills from the repo URL; override explicitly.
    const nameInput = screen.getByLabelText(/^Name/);
    await user.clear(nameInput);
    await user.type(nameInput, "shared-backend");

    // Native runtime shows Build Command and hides Docker Context.
    expect(screen.getByLabelText(/Build Command/i)).toBeInTheDocument();
    expect(
      screen.queryByLabelText(/Docker Build Context/i),
    ).not.toBeInTheDocument();
    await user.clear(screen.getByLabelText(/Build Command/i));
    await user.type(screen.getByLabelText(/Build Command/i), "npm run build");

    // Expand Advanced -> workspace env group shown, environment-scoped group excluded.
    await user.click(screen.getByRole("button", { name: /Advanced/i }));
    expect(screen.getByText("shared-build-env")).toBeInTheDocument();
    expect(screen.queryByText("prod-only-env")).not.toBeInTheDocument();
    await user.click(screen.getByLabelText("shared-build-env"));

    // Link api-web service.
    await user.click(screen.getByLabelText(/api-web/));

    await user.click(
      screen.getByRole("button", { name: "Create Build Source" }),
    );

    expect(mockCreate).toHaveBeenCalledWith({
      name: "shared-backend",
      projectId: "prj-1",
      git: {
        repoUrl: "https://github.com/acme/my-api",
        runtime: "node",
        buildCommand: "npm run build",
      },
      envGroupIds: ["evg-ws"],
      serviceIds: ["srv-web"],
    });
    expect(router.state.location.pathname).toBe("/build-sources/bds-new");
  });

  // w10/m1021: where Render's form has a Region picker, the page states the
  // data center the source will build in, from bex-api's DefaultDataCenter,
  // and the create names no region (ADR128).
  it("states the data center, offers no region, and creates without one", async () => {
    mockCreate.mockResolvedValue({ id: "bds-new", name: "my-api" });
    const user = userEvent.setup();
    renderWizard(<CreateBuildSourcePage />);
    await screen.findByRole("heading", { name: "New Build Source" });
    await user.click(screen.getByRole("tab", { name: /Public Git/i }));
    await user.type(
      screen.getByLabelText("Repository URL"),
      "https://github.com/acme/my-api",
    );
    // The git build settings are open, and none of them is a region.
    expect(screen.getByLabelText(/^Branch/)).toBeInTheDocument();
    await expectDataCenterRowAndNoRegion();

    await user.click(
      screen.getByRole("button", { name: "Create Build Source" }),
    );
    expect(mockCreate).toHaveBeenCalledTimes(1);
    expect(mockCreate.mock.calls[0][0].git).not.toHaveProperty("region");
  });

  // w3-routine/323: Branch filled only while empty, so the first repository's
  // stayed for every later one, on both Git tabs.
  it("takes each chosen repository's branch, and keeps one typed for it across tabs", async () => {
    const repo = (id: number, name: string, defaultBranch: string) => ({
      id,
      fullName: `acme/${name}`,
      private: false,
      defaultBranch,
      htmlUrl: `https://github.com/acme/${name}`,
      cloneUrl: `https://github.com/acme/${name}.git`,
      accountLogin: "acme",
    });
    gitHubState.connected = true;
    gitHubState.repos = [
      repo(1, "old-app", "master"),
      repo(2, "new-app", "main"),
    ];
    mockCreate.mockResolvedValue({ id: "bds-new", name: "my-api" });
    const user = userEvent.setup();
    renderWizard(<CreateBuildSourcePage />);
    const branch = () => screen.getByLabelText(/^Branch/);

    await user.click(
      await screen.findByRole("button", { name: /acme\/old-app/ }),
    );
    expect(branch()).toHaveValue("master");
    await user.click(screen.getByRole("button", { name: "Change source" }));
    await user.click(screen.getByRole("button", { name: /acme\/new-app/ }));
    expect(branch()).toHaveValue("main");
    await user.clear(branch());
    await user.type(branch(), "dev");

    await user.click(screen.getByRole("button", { name: "Change source" }));
    await user.click(screen.getByRole("tab", { name: /Public Git/i }));
    await user.click(screen.getByLabelText("Repository URL"));
    await user.paste("https://github.com/acme/site");
    expect(branch()).toHaveValue("");
    await user.click(screen.getByRole("tab", { name: /GitHub/i }));
    expect(branch()).toHaveValue("dev");

    await user.click(
      screen.getByRole("button", { name: "Create Build Source" }),
    );
    expect(mockCreate).toHaveBeenCalledWith(
      expect.objectContaining({
        git: expect.objectContaining({
          repoUrl: "https://github.com/acme/new-app",
          branch: "dev",
        }),
      }),
    );
  });

  // w3-routine/329: Root Directory filled only while empty, so the first
  // link's folder stayed for every later repository.
  it("gives each repository its own link's folder, or none, and keeps a typed one across tabs", async () => {
    mockCreate.mockResolvedValue({ id: "bds-new", name: "my-api" });
    const user = userEvent.setup();
    renderWizard(<CreateBuildSourcePage />);
    await user.click(await screen.findByRole("tab", { name: /Public Git/i }));
    const url = () => screen.getByLabelText("Repository URL");
    const folder = () => screen.getByLabelText(/^Root Directory/);
    const enter = async (value: string) => {
      await user.clear(url());
      await user.paste(value);
      await user.tab();
    };

    await enter(
      "https://github.com/vercel/next.js/tree/canary/examples/hello-world",
    );
    await waitFor(() => expect(folder()).toHaveValue("examples/hello-world"));
    await enter(
      "https://github.com/withastro/astro/tree/main/examples/minimal",
    );
    await waitFor(() => expect(folder()).toHaveValue("examples/minimal"));
    await enter("https://github.com/octocat/Hello-World");
    expect(folder()).toHaveValue("");

    await user.type(folder(), "apps/web");
    await user.click(screen.getByRole("tab", { name: /Existing Image/i }));
    await user.click(screen.getByRole("tab", { name: /Public Git/i }));
    expect(folder()).toHaveValue("apps/web");
    await user.click(
      screen.getByRole("button", { name: "Create Build Source" }),
    );
    expect(mockCreate).toHaveBeenCalledWith(
      expect.objectContaining({
        git: expect.objectContaining({
          repoUrl: "https://github.com/octocat/Hello-World",
          rootDir: "apps/web",
        }),
      }),
    );
  });

  // w3-routine/332: these stayed for the next repository, which was then built
  // with the last one's Dockerfile Path and variables.
  it("starts its fields afresh for another repository, and keeps them for the same one and across tabs", async () => {
    mockCreate.mockResolvedValue({ id: "bds-new", name: "my-api" });
    const user = userEvent.setup();
    renderWizard(<CreateBuildSourcePage initialProjectId="prj-1" />);
    const name = () => screen.getByLabelText(/^Name/);
    const url = () => screen.getByLabelText("Repository URL");
    const enter = async (value: string) => {
      await user.clear(url());
      await user.type(url(), value);
      await user.tab();
    };
    const values = () =>
      [
        /^Name/,
        /^Dockerfile Path/,
        /^Docker Build Context/,
        "Variable 1 key",
      ].map((label) => screen.getByLabelText<HTMLInputElement>(label).value);

    // Named before it has a source: the first one takes it.
    await user.type(await screen.findByLabelText(/^Name/), "backend");
    await user.click(screen.getByRole("tab", { name: /Public Git/i }));
    await enter("https://github.com/acme/old-app");
    expect(name()).toHaveValue("backend");
    const runtime = () => screen.getByRole("combobox", { name: /Runtime/i });
    await user.click(runtime());
    await user.click(screen.getByRole("option", { name: "Docker" }));
    await user.type(
      screen.getByLabelText(/^Dockerfile Path/),
      "old/Dockerfile",
    );
    await user.type(screen.getByLabelText(/^Docker Build Context/), "old");
    await user.click(screen.getByRole("button", { name: /Advanced/i }));
    await user.type(screen.getByLabelText("Variable 1 key"), "OLD_KEY");
    await user.click(screen.getByLabelText("shared-build-env"));
    await user.click(screen.getByLabelText(/api-web/));
    const typed = ["backend", "old/Dockerfile", "old", "OLD_KEY"];
    expect(values()).toEqual(typed);

    await user.click(screen.getByRole("tab", { name: /GitHub/i }));
    await user.click(screen.getByRole("tab", { name: /Public Git/i }));
    expect(values()).toEqual(typed);
    await enter("https://github.com/acme/old-app.git");
    expect(values()).toEqual(typed);

    mockClearNameTaken.mockClear();
    await enter("https://github.com/acme/new-app");
    expect(name()).toHaveValue("new-app");
    expect(runtime()).toHaveTextContent("Node");
    await user.click(
      screen.getByRole("button", { name: "Create Build Source" }),
    );
    expect(mockCreate).toHaveBeenCalledWith({
      name: "new-app",
      projectId: "prj-1",
      git: {
        repoUrl: "https://github.com/acme/new-app",
        runtime: "node",
        buildCommand: "npm install",
      },
    });
    // A name refused for the last repository is not this one's.
    expect(mockClearNameTaken).toHaveBeenCalled();
  });

  // w3-routine/m835: every repository was a Node one here, its build command
  // only a suggestion the create left out.
  it("takes a public repository's runtime and build command, each its own", async () => {
    const APP = "https://github.com/acme/flask-app";
    const OTHER = "https://github.com/acme/go-app";
    const asked = holdRepoRuntimes(client);
    mockCreate.mockResolvedValue({ id: "bds-new", name: "my-api" });
    const user = userEvent.setup();
    renderWizard(<CreateBuildSourcePage />);
    await user.click(await screen.findByRole("tab", { name: /Public Git/i }));
    const url = () => screen.getByLabelText("Repository URL");
    const enter = async (value: string) => {
      await user.clear(url());
      await user.paste(value);
    };
    const runtime = () => screen.getByRole("combobox", { name: /Runtime/i });
    const command = () => screen.getByLabelText(/Build Command/i);

    await enter(APP);
    await waitFor(() => expect(asked).toHaveLength(1));
    expect(asked[0]).toMatchObject({ repo: APP, branch: null, rootDir: null });

    // Another one, whose answer comes first.
    await enter(OTHER);
    await waitFor(() => expect(asked).toHaveLength(2));
    asked[1].answer("go");
    await waitFor(() => expect(runtime()).toHaveTextContent("Go"));
    await act(async () => asked[0].answer("python"));
    expect(command()).toHaveValue("go build -o app .");
    expect(runtime()).toHaveTextContent("Go");

    await enter(APP);
    await waitFor(() => expect(asked).toHaveLength(3));
    asked[2].answer("python");
    await waitFor(() => expect(runtime()).toHaveTextContent("Python 3"));
    expect(command()).toHaveValue("pip install -r requirements.txt");
    await user.click(
      screen.getByRole("button", { name: "Create Build Source" }),
    );
    expect(mockCreate).toHaveBeenCalledWith(
      expect.objectContaining({
        git: {
          repoUrl: APP,
          runtime: "python",
          buildCommand: "pip install -r requirements.txt",
        },
      }),
    );
  });

  it("reads a pasted link at its branch and folder, and leaves what the customer set", async () => {
    const asked = holdRepoRuntimes(client);
    const user = userEvent.setup();
    renderWizard(<CreateBuildSourcePage />);
    await user.click(await screen.findByRole("tab", { name: /Public Git/i }));
    const url = () => screen.getByLabelText("Repository URL");
    const runtime = () => screen.getByRole("combobox", { name: /Runtime/i });
    const command = () => screen.getByLabelText(/Build Command/i);

    await user.click(url());
    await user.paste("https://github.com/acme/mono/tree/dev/services/api");
    await user.tab();
    await waitFor(() => expect(asked).toHaveLength(1));
    expect(asked[0]).toMatchObject({
      repo: "https://github.com/acme/mono",
      branch: "dev",
      rootDir: "services/api",
    });
    await user.clear(command());
    await user.type(command(), "make");
    asked[0].answer("python");
    await user.type(screen.getByLabelText(/^Root Directory/), "/v2");
    await waitFor(() => expect(asked).toHaveLength(2));
    expect(asked[1]).toMatchObject({ rootDir: "services/api/v2" });
    await act(async () => asked[1].answer("python"));
    expect(runtime()).toHaveTextContent("Node");
    expect(command()).toHaveValue("make");
  });

  it("asks at once for a repository picked on the GitHub tab, whose own answer it shows", async () => {
    const repo = (id: number, name: string) => ({
      id,
      fullName: `acme/${name}`,
      private: true,
      defaultBranch: "main",
      htmlUrl: `https://github.com/acme/${name}`,
      cloneUrl: `https://github.com/acme/${name}.git`,
      accountLogin: "acme",
    });
    gitHubState.connected = true;
    gitHubState.repos = [repo(1, "slow-app"), repo(2, "ruby-app")];
    const asked = holdRepoRuntimes(client);
    const user = userEvent.setup();
    renderWizard(<CreateBuildSourcePage />);
    const runtime = () => screen.getByRole("combobox", { name: /Runtime/i });

    await user.click(
      await screen.findByRole("button", { name: /acme\/slow-app/ }),
    );
    await user.click(screen.getByRole("button", { name: "Change source" }));
    await user.click(screen.getByRole("button", { name: /acme\/ruby-app/ }));
    expect(asked.map(({ repo, branch }) => [repo, branch])).toEqual([
      ["https://github.com/acme/slow-app.git", "main"],
      ["https://github.com/acme/ruby-app.git", "main"],
    ]);
    asked[1].answer("ruby");
    await waitFor(() => expect(runtime()).toHaveTextContent("Ruby"));
    await act(async () => asked[0].answer("docker"));
    expect(screen.getByLabelText(/Build Command/i)).toHaveValue(
      "bundle install",
    );
    expect(runtime()).toHaveTextContent("Ruby");
  });

  // w3-routine/334
  it("keeps what was set for an image's other tag, and starts afresh for another image", async () => {
    const user = userEvent.setup();
    renderWizard(<CreateBuildSourcePage initialProjectId="prj-1" />);
    const name = () => screen.getByLabelText(/^Name/);
    const enter = async (value: string) => {
      const field = screen.getByLabelText("Image URL");
      await user.clear(field);
      await user.type(field, value);
    };
    // Named before it has a source: the first one takes it.
    await user.type(await screen.findByLabelText(/^Name/), "backend");
    await user.click(screen.getByRole("tab", { name: /Existing Image/i }));
    await enter("ghcr.io/acme/web:1");
    await user.click(screen.getByLabelText(/api-web/));
    await enter("ghcr.io/acme/web:2");
    expect(name()).toHaveValue("backend");
    expect(screen.getByLabelText(/api-web/)).toBeChecked();

    await enter("ghcr.io/acme/worker:1");
    expect(name()).toHaveValue("worker");
    expect(screen.getByLabelText(/api-web/)).not.toBeChecked();
  });

  // w2/m863: Render looks a typed branch up before it creates, refuses one
  // the repository lacks, and saves the repository's spelling.
  it("refuses a branch the repository lacks, then creates with the repository's spelling", async () => {
    mockCreate.mockResolvedValue({ id: "bds-new", name: "my-api" });
    branchLookup.checkBranch
      .mockResolvedValueOnce({ status: "missing" })
      .mockResolvedValueOnce({ status: "found", name: "dev" });
    const user = userEvent.setup();
    renderWizard(<CreateBuildSourcePage />);
    await screen.findByRole("heading", { name: "New Build Source" });
    await user.click(screen.getByRole("tab", { name: /Public Git/i }));
    await user.type(
      screen.getByLabelText("Repository URL"),
      "https://github.com/acme/my-api",
    );
    await user.type(screen.getByLabelText(/Build Command/i), "npm run build");
    const branch = screen.getByLabelText(/^Branch/);
    await user.type(branch, "nope");
    await user.click(
      screen.getByRole("button", { name: "Create Build Source" }),
    );

    await waitFor(() =>
      expect(branch).toHaveAccessibleDescription(
        expect.stringContaining(
          "Branch not found in this repository. Choose another branch.",
        ),
      ),
    );
    expect(branch).toHaveFocus();
    expect(screen.getByText(/^There are errors above/)).toBeInTheDocument();
    expect(branchLookup.checkBranch).toHaveBeenCalledWith(
      "https://github.com/acme/my-api",
      "nope",
      undefined,
    );
    expect(mockCreate).not.toHaveBeenCalled();

    await user.clear(branch);
    await user.type(branch, "Dev");
    await user.click(
      screen.getByRole("button", { name: "Create Build Source" }),
    );
    await waitFor(() =>
      expect(mockCreate).toHaveBeenCalledWith(
        expect.objectContaining({
          git: expect.objectContaining({ branch: "dev" }),
        }),
      ),
    );
  });

  // w4/776: Render's create form refuses a variable row with no key beside
  // other rows once submitted; the card holding it opens to say Required.
  it("refuses a blank variable row beside others on submit, opening Advanced to mark it", async () => {
    mockCreate.mockResolvedValue({ id: "bds-new", name: "my-api" });
    const user = userEvent.setup();
    renderWizard(<CreateBuildSourcePage initialProjectId="prj-1" />);
    await screen.findByRole("heading", { name: "New Build Source" });
    await user.click(screen.getByRole("tab", { name: /Public Git/i }));
    await user.type(
      screen.getByLabelText("Repository URL"),
      "https://github.com/acme/my-api",
    );
    await user.type(screen.getByLabelText(/Build Command/i), "npm run build");
    const advanced = screen.getByRole("button", { name: /Advanced/i });
    await user.click(advanced);
    await user.type(screen.getByLabelText("Variable 1 key"), "A");
    await user.click(screen.getByRole("button", { name: "Add Variable" }));
    // Folded away, the blank row is still in the draft.
    await user.click(advanced);
    expect(screen.queryByLabelText("Variable 2 key")).toBeNull();

    const submit = screen.getByRole("button", { name: "Create Build Source" });
    await user.click(submit);
    expect(mockCreate).not.toHaveBeenCalled();
    const blank = screen.getByLabelText("Variable 2 key");
    expect(blank).toHaveAccessibleDescription("Required");
    expect(blank).toHaveFocus();

    await user.click(screen.getByRole("button", { name: "Remove variable 2" }));
    await user.click(submit);
    expect(mockCreate).toHaveBeenCalledWith(
      expect.objectContaining({ envVars: [{ key: "A", value: "" }] }),
    );
  });

  it("hides git build settings and build-time environment for Docker image sources", async () => {
    mockCreate.mockResolvedValue({ id: "bds-img", name: "nginx" });
    const user = userEvent.setup();
    renderWizard(<CreateBuildSourcePage />);

    await screen.findByRole("heading", { name: "New Build Source" });

    // Switch to Existing Image tab.
    await user.click(screen.getByRole("tab", { name: /Existing Image/i }));
    expect(screen.queryByLabelText(/Build Command/i)).not.toBeInTheDocument();
    expect(
      screen.queryByRole("button", { name: /Advanced/i }),
    ).not.toBeInTheDocument();

    await user.type(
      screen.getByLabelText("Image URL"),
      "ghcr.io/acme/nginx:1.27",
    );

    await user.click(
      screen.getByRole("button", { name: "Create Build Source" }),
    );

    expect(mockCreate).toHaveBeenCalledWith({
      name: "nginx",
      image: {
        imageUrl: "ghcr.io/acme/nginx:1.27",
      },
    });
  });

  it("renders inline BUILD_SOURCE_NAME_TAKEN and actionable BUILD_SOURCE_PARTIALLY_LINKED alert", async () => {
    createHookState.nameTaken = true;
    createHookState.partiallyLinked = {
      buildSourceId: "bds-partial-1",
      linkedServiceIds: ["srv-web"],
      failedServiceId: "srv-worker",
      message: "partial link failure",
    };

    const user = userEvent.setup();
    renderWizard(<CreateBuildSourcePage />);

    await screen.findByRole("heading", { name: "New Build Source" });
    await user.type(screen.getByLabelText(/^Name/), "dup-name");

    expect(
      screen.getByText(
        'A build source named "dup-name" already exists in this workspace.',
      ),
    ).toBeInTheDocument();
    expect(
      screen.getByText("Build source created with partial service links"),
    ).toBeInTheDocument();
    expect(screen.getByText(/bds-partial-1/)).toBeInTheDocument();
    expect(screen.getByText("Linked: api-web")).toBeInTheDocument();
    expect(screen.getByText("Failed to link: jobs-worker")).toBeInTheDocument();
    expect(
      screen.getByRole("link", { name: "Open Build Source" }),
    ).toHaveAttribute("href", "/build-sources/bds-partial-1");
  });

  it("blocks Viewers (canCreate: false) from seeing the create form", async () => {
    capabilitiesState.canCreate = false;
    renderWizard(<CreateBuildSourcePage />);

    expect(
      await screen.findByText(
        "You need Developer or Admin permissions in this workspace to create a build source.",
      ),
    ).toBeInTheDocument();
    expect(
      screen.queryByRole("button", { name: "Create Build Source" }),
    ).not.toBeInTheDocument();
  });

  it("keeps the open draft and holds submit while capabilities refresh", async () => {
    const user = userEvent.setup();
    const { setCapabilities, container } = renderWizard(
      <CreateBuildSourcePage initialProjectId="prj-1" />,
    );
    await user.click(await screen.findByRole("tab", { name: /Public Git/i }));
    await user.type(
      screen.getByLabelText("Repository URL"),
      "https://github.com/example/web",
    );
    await user.type(screen.getByLabelText(/Build Command/i), "npm run build");
    const advanced = screen.getByRole("button", { name: /Advanced/i });
    await user.click(advanced);
    const name = screen.getByLabelText(/^Name/);
    await user.click(name);
    const submit = screen.getByRole("button", { name: "Create Build Source" });
    expect(submit).toBeEnabled();

    setCapabilities({ canCreate: false, loaded: false });

    expect(screen.getByLabelText(/^Name/)).toBe(name);
    expect(name).toHaveFocus();
    expect(advanced).toHaveAttribute("aria-expanded", "true");
    expect(submit).toBeDisabled();
    expect(submit).toHaveAccessibleDescription(
      "Checking whether you can perform this action…",
    );
    expect(
      container.querySelector('[data-route-skeleton="build-source-create"]'),
    ).toBeNull();

    setCapabilities({ canCreate: true, loaded: true });
    expect(submit).toBeEnabled();
    expect(name).toHaveFocus();
    expect(advanced).toHaveAttribute("aria-expanded", "true");

    setCapabilities({ generation: 2, canCreate: false, loaded: false });
    expect(
      container.querySelector('[data-route-skeleton="build-source-create"]'),
    ).not.toBeNull();
    expect(name).not.toBeInTheDocument();

    setCapabilities({ generation: 2, canCreate: false, loaded: true });
    expect(
      screen.getByText(/You need Developer or Admin permissions/),
    ).toBeInTheDocument();
    expect(submit).not.toBeInTheDocument();
  });

  it("draws the route's frame, never the form or the refusal, while capabilities are still loading", async () => {
    // The server never has the workspace's capabilities: a direct load paints
    // this, and the form replaces it in place once they are read (w1/247).
    capabilitiesState.canCreate = false;
    capabilitiesState.loaded = false;
    const { container } = renderWizard(<CreateBuildSourcePage />);

    await screen.findByText("New Build Source");
    const frame = container.querySelector(
      '[data-route-skeleton="build-source-create"]',
    );
    expect(frame).not.toBeNull();
    expect(frame?.querySelector("[data-page-footer]")).not.toBeNull();
    expect(container.querySelector("input, select, textarea")).toBeNull();
    expect(
      screen.queryByRole("button", { name: "Create Build Source" }),
    ).not.toBeInTheDocument();
    expect(
      screen.queryByText(
        "You need Developer or Admin permissions in this workspace to create a build source.",
      ),
    ).not.toBeInTheDocument();
  });

  it("frames each row, the Advanced card and the Link Services card with the form's own words", async () => {
    vi.mocked(useCachedGitConnected).mockReturnValue(false);
    vi.mocked(useCachedLinkableServices).mockReturnValue(
      servicesState.services.filter(
        (service) => service.type !== "static_site",
      ) as never,
    );
    const words = (root: HTMLElement) => ({
      rows: [...root.querySelectorAll<HTMLElement>(`.${ROW_CLASS}`)].map(
        (row) => row.firstElementChild?.textContent,
      ),
      tabs: [...root.querySelectorAll("[role=tab]")].map(
        (tab) => tab.textContent,
      ),
      cards: [
        ...root.querySelectorAll<HTMLElement>(
          '[data-region="build-settings"] > :last-child, [data-skeleton-region="build-settings"] > :last-child, [data-region="link-services"] > *, [data-skeleton-region="link-services"] > *',
        ),
      ].map((card) => card.textContent),
    });

    const pending = renderWizard(<CreateBuildSourceRouteSkeleton />);
    await screen.findByText("New Build Source");
    const framed = words(pending.container);
    pending.unmount();

    const ready = renderWizard(<CreateBuildSourcePage />);
    await screen.findByRole("heading", { name: "New Build Source" });
    const drawn = words(ready.container);

    expect(framed.rows).toHaveLength(8);
    expect(framed).toEqual(drawn);
    expect(framed.cards[1]).toContain("api-web");
    expect(framed.cards[1]).not.toContain("marketing-docs");
  });

  it("frames the Link Services card's empty sentence until the services are read", async () => {
    const { container } = renderWizard(<CreateBuildSourceRouteSkeleton />);
    await screen.findByText("New Build Source");
    expect(
      container.querySelector('[data-skeleton-region="link-services"]'),
    ).toHaveTextContent("No linkable services in this workspace yet.");
  });

  it("skeleton matches ready-state regions in order and shares PageFrame width", async () => {
    const pending = renderWizard(<CreateBuildSourceRouteSkeleton />);
    await screen.findByText("New Build Source");
    const entry = ROUTE_SKELETON_MANIFEST["/build-sources/new"];
    const skeletonRegions = [
      ...pending.container.querySelectorAll<HTMLElement>(
        "[data-skeleton-region]",
      ),
    ].map((el) => el.dataset.skeletonRegion);
    for (const region of entry.regions) {
      expect(skeletonRegions).toContain(region);
    }
    expect(Boolean(pending.container.querySelector("[data-page-footer]"))).toBe(
      true,
    );
    // The form opens with Submit held until a source is chosen: the frame's
    // pinned bar holds that reason's line, inkless (w1/190).
    expect(
      pending.container.querySelector("[data-page-footer] .invisible"),
    ).toHaveTextContent("Choose a Git repository or Docker image to continue.");
    pending.unmount();

    const ready = renderWizard(<CreateBuildSourcePage />);
    await screen.findByRole("heading", { name: "New Build Source" });
    const readyRegions = [
      ...ready.container.querySelectorAll<HTMLElement>("[data-region]"),
    ].map((el) => el.dataset.region);
    expect(readyRegions).toEqual([
      "source-picker",
      "details",
      "build-settings",
      "link-services",
    ]);
    expect(Boolean(ready.container.querySelector("[data-page-footer]"))).toBe(
      true,
    );
    expect(
      ready.container.querySelector("[data-page-footer]"),
    ).toHaveTextContent("Choose a Git repository or Docker image to continue.");
  });
});

// w3-routine/m836: the button was off until the form was complete, where
// Render's takes the press and marks what is missing.
describe("CreateBuildSourcePage pressed with empty and wrong fields", () => {
  const button = () =>
    screen.getByRole("button", { name: "Create Build Source" });
  const line = () => screen.queryByText(/^There are errors above/);

  async function open() {
    mockCreate.mockResolvedValue({ id: "bds-new", name: "app" });
    const user = userEvent.setup();
    renderWizard(<CreateBuildSourcePage />);
    await user.click(await screen.findByRole("tab", { name: /Public Git/i }));
    return user;
  }

  it("marks an emptied Name and Build Command in Render's words, and a folder it refuses, then creates", async () => {
    const user = await open();
    await user.type(
      screen.getByLabelText("Repository URL"),
      "https://github.com/acme/app",
    );
    await user.clear(screen.getByLabelText("Name"));
    await user.clear(screen.getByLabelText("Build Command"));
    await user.type(screen.getByLabelText(/^Root Directory/), "../x");
    expect(screen.queryByText("Name is required")).toBeNull();
    await expectPressMarksFields({
      user,
      button,
      create: mockCreate,
      fields: {
        Name: { says: "Name is required", fill: "backend" },
        "Build Command": {
          says: "Build command is required",
          fill: "npm run build",
        },
        "Root Directory": { says: "no .. segment", fill: "api" },
      },
    });
    await user.click(button());
    await waitFor(() => expect(mockCreate).toHaveBeenCalledTimes(1));
  });

  // Docker builds from its Dockerfile, and an image is built already.
  it("asks Docker and an image for no build command", async () => {
    const user = await open();
    await user.type(
      screen.getByLabelText("Repository URL"),
      "https://github.com/acme/app",
    );
    await user.click(screen.getByRole("combobox", { name: /Runtime/i }));
    await user.click(screen.getByRole("option", { name: "Docker" }));
    const only = {
      user,
      button,
      create: mockCreate,
      fields: { Name: { says: "Name is required", fill: "backend" } },
    };
    await user.clear(screen.getByLabelText("Name"));
    await expectPressMarksFields(only);

    await user.click(screen.getByRole("tab", { name: /Existing Image/i }));
    await user.type(screen.getByLabelText("Image URL"), "nginx:1.27");
    await user.clear(screen.getByLabelText("Name"));
    await expectPressMarksFields(only);
  });

  it("is held without a source, whatever else is empty, and starts afresh with another", async () => {
    const user = await open();
    const held = "Choose a Git repository or Docker image to continue.";
    await user.click(screen.getByLabelText("Name"));
    await user.keyboard("{Enter}");
    expect(button()).toBeDisabled();
    expect(button()).toHaveAccessibleDescription(held);
    expect(document.querySelector('[aria-invalid="true"]')).toBeNull();
    expect(line()).toBeNull();

    const url = screen.getByLabelText("Repository URL");
    await user.type(url, "https://github.com/acme/app");
    await user.clear(screen.getByLabelText("Name"));
    await user.click(button());
    expect(line()).toBeInTheDocument();

    await user.clear(url);
    expect(button()).toHaveAccessibleDescription(held);
    expect(line()).toBeNull();
    await user.type(url, "https://github.com/acme/api");
    await user.clear(screen.getByLabelText("Name"));
    expect(screen.queryByText("Name is required")).toBeNull();
    expect(line()).toBeNull();
  });
});

// w3-routine/351: Enter did nothing here, where Render's form submits.
describe("CreateBuildSourcePage's Enter", () => {
  const APP = "https://github.com/acme/app";
  const CREATED = { id: "bds-new", name: "app" };

  /** Opens the page on a public repository, which names the Build Source. */
  async function publicRepository() {
    mockCreate.mockResolvedValue(CREATED);
    const user = userEvent.setup();
    const view = renderWizard(<CreateBuildSourcePage />);
    await user.click(await screen.findByRole("tab", { name: /Public Git/i }));
    await user.click(screen.getByLabelText("Repository URL"));
    await user.paste(APP);
    return { user, ...view };
  }

  it("creates one Build Source from Name, and none without a source", async () => {
    const next = held<void>();
    opening = next.promise;
    const user = userEvent.setup();
    renderWizard(<CreateBuildSourcePage />);
    const name = await screen.findByLabelText(/^Name/);
    await user.type(name, "backend{Enter}");
    expect(mockCreate).not.toHaveBeenCalled();

    await user.click(screen.getByRole("tab", { name: /Existing Image/i }));
    await user.type(screen.getByLabelText("Image URL"), "nginx:1.27");
    await expectEnterCreatesOnce({
      user,
      field: name,
      create: mockCreate,
      created: CREATED,
    });
    next.release();
    expect(await screen.findByTestId("build-source-detail-dest")).toBeVisible();
  });

  it("stays in the source and in the lists being filled in", async () => {
    const { user } = await publicRepository();
    expect(
      screen.getByRole("button", { name: "Create Build Source" }),
    ).toBeEnabled();
    await user.keyboard("{Enter}");

    await user.click(screen.getByRole("button", { name: /Advanced/i }));
    await user.type(screen.getByLabelText("Variable 1 key"), "A{Enter}");
    await user.click(screen.getByRole("button", { name: "Add ignored path" }));
    await user.type(
      screen.getByRole("textbox", { name: "Ignored Paths" }),
      "docs/**{Enter}",
    );
    await user.click(screen.getByRole("button", { name: "Add Secret File" }));
    await user.type(
      screen.getByLabelText("File name for secret file 1"),
      ".env{Enter}",
    );
    expect(mockCreate).not.toHaveBeenCalled();
  });

  // The folder's answer is on its way, and is what a click a moment later
  // would send.
  it("waits for the folder's runtime, then creates with it, if the customer still may", async () => {
    const { user, setCapabilities } = await publicRepository();
    let allowed = true;
    setCapabilities({ allows: () => allowed });
    const enterFolder = async (typed: string) => {
      const asked = holdRepoRuntimes(client);
      await user.type(
        screen.getByLabelText(/^Root Directory/),
        `${typed}{Enter}`,
      );
      await waitFor(() => expect(asked).toHaveLength(1));
      return asked[0];
    };

    const withdrawn = await enterFolder("api");
    allowed = false;
    await act(async () => withdrawn.answer("python"));
    expect(mockCreate).not.toHaveBeenCalled();

    allowed = true;
    const read = await enterFolder("/v2");
    expect(read).toMatchObject({ repo: APP, rootDir: "api/v2" });
    expect(mockCreate).not.toHaveBeenCalled();
    await act(async () => read.answer("go"));
    expect(mockCreate).toHaveBeenCalledWith(
      expect.objectContaining({
        git: {
          repoUrl: APP,
          rootDir: "api/v2",
          runtime: "go",
          buildCommand: "go build -o app .",
        },
      }),
    );
  });
});
