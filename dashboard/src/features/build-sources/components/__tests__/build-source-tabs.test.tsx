import { beforeEach, describe, expect, it, vi } from "vitest";
import { act, render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { loadSavedValue, replaceSavedValue } from "@/test/env-draft";
import {
  RouterProvider,
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
} from "@tanstack/react-router";
import { mockCapabilities } from "@/test/mocks/capabilities";
import { mockWorkspaceContext } from "@/test/mocks/workspace";
import type { BuildSourceView } from "@/features/build-sources/types";
import { BuildSourceDetailContext } from "../build-source-detail-context";
import { BuildSourceServicesTab } from "../build-source-services-tab";
import { BuildSourceEnvironmentTab } from "../build-source-environment-tab";
import { useOidcRecommendedProviders } from "@/features/services/hooks/use-oidc-recommendation";
import { FAKE } from "@/features/services/lib/__tests__/oidc-fakes";
import { BuildSourceSettingsTab } from "../build-source-settings-tab";
import { BuildSourceEnvironmentTabSkeleton } from "../build-source-skeletons";
import { useCachedEnvironmentFrame } from "@/features/services/hooks/use-cached-environment-frame";

const capabilitiesState = vi.hoisted(() => ({
  canCreate: true,
  canViewSensitive: true,
}));
const linkMock = vi.hoisted(() =>
  vi.fn(async (_buildSourceId: string, serviceIds: string[]) => ({
    entries: serviceIds.map((serviceId) => ({ serviceId, status: "linked" })),
    error: null,
  })),
);
const updateMock = vi.hoisted(() => vi.fn());
const removeMock = vi.hoisted(() => vi.fn(async () => true));
const updateState = vi.hoisted(() => ({
  nameTaken: false,
  busy: false,
  clearNameTaken: vi.fn(),
}));
const envSaveMock = vi.hoisted(() =>
  vi.fn(async () => ({
    refreshFailed: false,
    rolledOut: false,
    rolloutError: null as string | null,
    buildId: null as string | null,
  })),
);
const envGroupLinkMock = vi.hoisted(() => vi.fn(async () => true));
const revealEnvMock = vi.hoisted(() => vi.fn(async () => "secret-val"));
const revealFileMock = vi.hoisted(() => vi.fn(async () => "file-content"));
const downloadTextFile = vi.hoisted(() => vi.fn());
const toastSuccess = vi.hoisted(() => vi.fn());
const toastWarning = vi.hoisted(() => vi.fn());
const toastError = vi.hoisted(() => vi.fn());
const envGroupUnlinkMock = vi.hoisted(() => vi.fn(async () => true));
// Render's branch lookup before Settings saves a branch (w2/m863): a
// repository bex cannot read unless a test answers otherwise.
const checkBranchMock = vi.hoisted(() =>
  vi.fn(
    async (
      _repo: string,
      _branch: string,
    ): Promise<{ status: string; name?: string }> => ({ status: "unchecked" }),
  ),
);
// The workspace's groups still loading (w1/210).
const envGroupsLoading = vi.hoisted(() => ({ on: false }));
// realGroupMutations runs the real link hook over the GraphQL answer below,
// for a test that follows a link to what it started (w4/773).
const realGroupMutations = vi.hoisted(() => ({ on: false }));
const graphQLMutate = vi.hoisted(() =>
  vi.fn(async () => ({
    data: { linkEnvGroup: { deployId: null, buildId: "bld-1" } },
  })),
);

vi.mock("@/common/lib/download-file", () => ({ downloadTextFile }));
vi.mock("sonner", () => ({
  toast: { success: toastSuccess, error: toastError, warning: toastWarning },
}));
vi.mock("@apollo/client/react", () => ({
  useApolloClient: () => ({
    refetchQueries: vi.fn(async () => []),
  }),
  useMutation: () => [graphQLMutate, { loading: false }],
  useQuery: () => ({
    data: {
      projects: [{ id: "prj-1", name: "Core" }],
      workspaceEnvironments: [
        {
          id: "env-1",
          projectId: "prj-1",
          name: "staging",
          protectedStatus: "unprotected",
          serviceIds: [
            "srv-linked",
            "srv-eligible",
            "srv-other-region",
            "srv-static",
          ],
        },
      ],
      services: [
        {
          id: "srv-linked",
          name: "api-web",
          displayName: null,
          type: "web_service",
          dataCenter: {
            __typename: "DataCenter",
            id: "fsn1",
            name: "Falkenstein, Germany",
          },
          runtime: "node",
          builder: null,
          startCommand: "npm start",
          command: null,
          autoDeploy: true,
          autoDeployTrigger: "commit",
          suspended: "not_suspended",
          suspenders: [],
          buildSourceId: "bds-git-1",
          projectId: "prj-1",
          environmentId: "env-1",
        },
        {
          id: "srv-eligible",
          name: "worker-eligible",
          displayName: null,
          type: "background_worker",
          dataCenter: {
            __typename: "DataCenter",
            id: "fsn1",
            name: "Falkenstein, Germany",
          },
          runtime: "node",
          builder: null,
          startCommand: "npm run worker",
          command: null,
          autoDeploy: false,
          autoDeployTrigger: "off",
          suspended: "not_suspended",
          suspenders: [],
          buildSourceId: null,
          projectId: "prj-1",
          environmentId: "env-1",
        },
        {
          id: "srv-other-region",
          name: "oregon-svc",
          displayName: null,
          type: "web_service",
          dataCenter: {
            __typename: "DataCenter",
            id: "fsn1",
            name: "Falkenstein, Germany",
          },
          runtime: "node",
          builder: null,
          startCommand: "npm start",
          command: null,
          autoDeploy: true,
          autoDeployTrigger: "commit",
          suspended: "not_suspended",
          suspenders: [],
          buildSourceId: null,
          projectId: "prj-1",
          environmentId: "env-1",
        },
        {
          id: "srv-static",
          name: "docs-site",
          displayName: null,
          type: "static_site",
          dataCenter: {
            __typename: "DataCenter",
            id: "fsn1",
            name: "Falkenstein, Germany",
          },
          runtime: null,
          builder: null,
          startCommand: null,
          command: null,
          autoDeploy: true,
          autoDeployTrigger: "commit",
          suspended: "not_suspended",
          suspenders: [],
          buildSourceId: null,
          projectId: "prj-1",
          environmentId: "env-1",
        },
      ],
    },
    loading: false,
    error: undefined,
    refetch: vi.fn(async () => ({})),
  }),
}));
vi.mock("@/features/workspaces/context/hooks", () =>
  mockWorkspaceContext("tea-1"),
);
vi.mock("@/features/capabilities/hooks/use-capabilities", () => ({
  useCapabilities: () =>
    mockCapabilities({
      canCreate: capabilitiesState.canCreate,
      canViewSensitive: capabilitiesState.canViewSensitive,
    }),
}));
vi.mock("@/features/services/hooks/use-services", () => ({
  useServices: () => ({
    services: [
      {
        id: "srv-linked",
        name: "api-web",
        type: "web_service",
        dataCenter: { id: "fsn1", name: "Falkenstein, Germany" },
        autoDeploy: true,
        suspended: false,
        startCommand: "npm start",
      },
      {
        id: "srv-eligible",
        name: "worker-eligible",
        type: "background_worker",
        dataCenter: { id: "fsn1", name: "Falkenstein, Germany" },
        autoDeploy: false,
        suspended: false,
        startCommand: "npm run worker",
      },
      {
        id: "srv-other-region",
        name: "oregon-svc",
        type: "web_service",
        dataCenter: { id: "fsn1", name: "Falkenstein, Germany" },
        autoDeploy: true,
        suspended: false,
        startCommand: "npm start",
      },
      {
        id: "srv-static",
        name: "docs-site",
        type: "static_site",
        dataCenter: { id: "fsn1", name: "Falkenstein, Germany" },
        autoDeploy: true,
        suspended: false,
      },
    ],
  }),
}));
vi.mock("@/features/build-sources/hooks/use-link-services", () => ({
  useLinkServicesToBuildSource: () => linkMock,
}));
vi.mock("@/features/services/hooks/use-env-vars", () => ({
  useEnvVarKeys: () => ({
    keys: [{ id: "API_TOKEN", key: "API_TOKEN" }],
    loading: false,
    error: undefined,
    refetch: vi.fn(async () => []),
  }),
}));
vi.mock("@/features/services/hooks/use-secret-files", () => ({
  useSecretFileNames: () => ({
    names: [{ id: "cert.pem", name: "cert.pem" }],
    loading: false,
    error: undefined,
    refetch: vi.fn(async () => []),
  }),
}));
vi.mock("@/features/services/hooks/use-environment-draft-save", () => ({
  useEnvironmentDraftSave: () => ({
    save: envSaveMock,
    saving: false,
  }),
}));
vi.mock("@/features/build-sources/hooks/use-build-source-env", () => ({
  useRevealBuildSourceEnvVar: () => revealEnvMock,
  useRevealBuildSourceSecretFile: () => revealFileMock,
}));
vi.mock(
  "@/features/env-groups/hooks/use-env-groups",
  async (importOriginal) => {
    const actual =
      await importOriginal<
        typeof import("@/features/env-groups/hooks/use-env-groups")
      >();
    const stub = {
      useEnvGroupMutations: () => ({
        linkGroup: envGroupLinkMock,
        unlinkGroup: envGroupUnlinkMock,
        busy: false,
      }),
    };
    return {
      useEnvGroups: () => ({
        groups: envGroupsLoading.on
          ? []
          : [
              {
                id: "evg-ws-linked",
                name: "shared-build",
                ownerId: "tea-1",
                environmentId: null,
                serviceLinks: ["bds-git-1"],
                envVarKeys: ["NPM_TOKEN"],
                secretFileNames: [],
              },
              {
                id: "evg-ws-avail",
                name: "extra-build",
                ownerId: "tea-1",
                environmentId: null,
                serviceLinks: [],
                envVarKeys: ["CACHE_KEY"],
                secretFileNames: [],
              },
              {
                id: "evg-env-scoped",
                name: "prod-only",
                ownerId: "tea-1",
                environmentId: "evm-1",
                serviceLinks: [],
                envVarKeys: ["SECRET"],
                secretFileNames: [],
              },
            ],
        loading: envGroupsLoading.on,
        error: undefined,
        refetch: vi.fn(async () => []),
      }),
      useEnvGroupMutations: (
        ...args: Parameters<typeof actual.useEnvGroupMutations>
      ) =>
        (realGroupMutations.on ? actual : stub).useEnvGroupMutations(...args),
    };
  },
);
vi.mock("@/features/projects/hooks/use-projects", () => ({
  useProjects: () => ({ projects: [{ id: "prj-1", name: "Core" }] }),
}));
vi.mock("@/features/services/components/registry-credential-select", () => ({
  RegistryCredentialSelect: () => <div data-testid="registry-cred-select" />,
}));
vi.mock("@/features/build-sources/hooks/use-update-build-source", () => ({
  useUpdateBuildSource: () => ({
    update: updateMock,
    busy: updateState.busy,
    nameTaken: updateState.nameTaken,
    clearNameTaken: updateState.clearNameTaken,
  }),
}));
vi.mock("@/features/git/hooks/use-branch-lookup", () => ({
  useBranchLookup: () => ({
    checkBranch: checkBranchMock,
    refBranch: async () => null,
  }),
}));
vi.mock("@/features/build-sources/hooks/use-delete-build-source", () => ({
  useDeleteBuildSource: () => ({
    remove: removeMock,
    busy: false,
  }),
}));

const GIT_SOURCE: BuildSourceView = {
  id: "bds-git-1",
  name: "shared-api",
  ownerId: "tea-1",
  projectId: "prj-1",
  kind: "git",
  dataCenter: { id: "fsn1", name: "Falkenstein, Germany" },
  git: {
    repoUrl: "https://github.com/acme/shared-api",
    branch: "main",
    runtime: "node",
    buildCommand: "npm run build",
    rootDir: null,
    dockerfilePath: null,
    dockerContext: null,
    registryCredentialId: null,
    buildFilter: { paths: ["src/**"], ignoredPaths: [] },
  },
  image: null,
  serviceLinks: [{ id: "srv-linked", name: "api-web" }],
  latestBuild: null,
  createdAt: "2026-11-23T00:00:00Z",
  updatedAt: "2026-11-24T00:00:00Z",
  cursor: "bds-git-1",
};

function renderTab(ui: React.ReactNode, source: BuildSourceView = GIT_SOURCE) {
  const rootRoute = createRootRoute();
  const routes = [
    createRoute({
      getParentRoute: () => rootRoute,
      path: "/",
      component: () => (
        <BuildSourceDetailContext.Provider
          value={{
            buildSource: source,
            refetch: vi.fn(async () => source),
            buildLatestCommit: vi.fn(),
            buildingLatestCommit: false,
          }}
        >
          {ui}
        </BuildSourceDetailContext.Provider>
      ),
    }),
    createRoute({
      getParentRoute: () => rootRoute,
      path: "/build-sources",
      component: () => <div data-testid="list-route">List</div>,
    }),
    createRoute({
      getParentRoute: () => rootRoute,
      path: "/build-sources/$buildSourceId",
      component: () => <div data-testid="detail-route">Detail</div>,
    }),
    createRoute({
      getParentRoute: () => rootRoute,
      path: "/build-sources/$buildSourceId/builds/$buildId",
      component: () => <div data-testid="build-route">Build</div>,
    }),
    createRoute({
      getParentRoute: () => rootRoute,
      path: "/project/$projectId",
      component: () => null,
    }),
    createRoute({
      getParentRoute: () => rootRoute,
      path: "/services/$serviceId",
      component: () => null,
    }),
    createRoute({
      getParentRoute: () => rootRoute,
      path: "/services/$serviceId/settings",
      component: () => null,
    }),
    createRoute({
      getParentRoute: () => rootRoute,
      path: "/env-groups/$groupId",
      component: () => null,
    }),
  ];
  const router = createRouter({
    routeTree: rootRoute.addChildren(routes),
    history: createMemoryHistory({ initialEntries: ["/"] }),
    context: { client: {} as never, session: null },
  });
  return { router, ...render(<RouterProvider router={router} />) };
}

beforeEach(() => {
  vi.clearAllMocks();
  realGroupMutations.on = false;
  envGroupsLoading.on = false;
  capabilitiesState.canCreate = true;
  capabilitiesState.canViewSensitive = true;
  updateState.nameTaken = false;
  updateState.busy = false;
});

describe("BuildSourceServicesTab (w2/m614/t005)", () => {
  it("lists linked services and gates Link existing service on canCreate", async () => {
    renderTab(<BuildSourceServicesTab />);
    expect(
      await screen.findByRole("link", { name: "api-web" }),
    ).toHaveAttribute("href", "/services/srv-linked");
    expect(screen.getByText("Auto-deploy on")).toBeInTheDocument();
    // The linked service's data center, where it showed its region (w10/m1021).
    expect(screen.getByText("Falkenstein, Germany")).toBeInTheDocument();
    expect(
      screen.getByRole("link", { name: /Change source/i }),
    ).toHaveAttribute("href", "/services/srv-linked/settings");
  });

  it("disables Link services button for viewers", async () => {
    capabilitiesState.canCreate = false;
    renderTab(<BuildSourceServicesTab />);
    expect(
      await screen.findByRole("button", { name: "Link services" }),
    ).toBeDisabled();
  });

  it("links an eligible service from the Link services modal", async () => {
    const user = userEvent.setup();
    renderTab(<BuildSourceServicesTab />);

    await user.click(
      await screen.findByRole("button", { name: "Link services" }),
    );
    // Static sites and already-linked services are excluded unsearched. The
    // service created in Render's oregon is listed: a service links a Build
    // Source whatever region each names (ADR128 D5, w10/m1021).
    expect(screen.queryByText("docs-site")).toBeNull();
    expect(screen.getByText("oregon-svc")).toBeInTheDocument();
    expect(
      screen.getByRole("checkbox", { name: "Select oregon-svc" }),
    ).toBeEnabled();
    expect(screen.getByText("worker-eligible")).toBeInTheDocument();

    await user.click(
      screen.getByRole("checkbox", { name: "Select worker-eligible" }),
    );
    const submit = screen.getByRole("button", { name: "Link 1 service" });
    expect(submit).toBeEnabled();
    await user.click(submit);

    expect(linkMock).toHaveBeenCalledWith("bds-git-1", ["srv-eligible"]);
  });
});

describe("BuildSourceEnvironmentTab (w2/m614/t005)", () => {
  const editVars = async () =>
    within(
      await screen.findByRole("region", { name: "Environment Variables" }),
    ).getByRole("button", { name: "Edit" });
  const editFiles = async () =>
    within(
      await screen.findByRole("region", { name: "Secret Files" }),
    ).getByRole("button", { name: "Edit" });

  it("renders Render's two save choices and workspace env groups (excluding env-scoped)", async () => {
    const user = userEvent.setup();
    renderTab(<BuildSourceEnvironmentTab />);

    expect(
      await screen.findByText(
        "Save only applies changes on the next build. Save and rebuild starts one now.",
      ),
    ).toBeInTheDocument();
    expect(screen.getByText("API_TOKEN")).toBeInTheDocument();
    expect(screen.getByText("cert.pem")).toBeInTheDocument();
    expect(screen.getByText("shared-build")).toBeInTheDocument();
    expect(screen.getByText("extra-build")).toBeInTheDocument();
    expect(screen.queryByText("prod-only")).toBeNull();

    // Render's build source saves with "Save and rebuild" or "Save only",
    // "Save only" on the main button; nothing deploys (w1/m700).
    await user.click(await editVars());
    await user.click(screen.getByRole("button", { name: /Add variable/i }));
    expect(
      screen.getByRole("button", { name: "Save only" }),
    ).toBeInTheDocument();
    await user.click(
      screen.getByRole("button", { name: "Environment save options" }),
    );
    expect(
      screen.getAllByRole("menuitem").map((item) => item.textContent),
    ).toEqual(["Save and rebuild", "Save only"]);
    await user.keyboard("{Escape}");
    expect(screen.queryByRole("button", { name: /deploy/i })).toBeNull();
    await user.click(screen.getByRole("button", { name: "Cancel" }));

    // Link available workspace env group: Render's build source choices are
    // "Link and rebuild" and "Link only", preselecting "Link only" (w4/m740).
    await user.click(
      screen.getByRole("button", { name: "More ways to link extra-build" }),
    );
    expect(
      screen.getAllByRole("menuitem").map((item) => item.textContent),
    ).toEqual(["Link and rebuild", "Link only"]);
    await user.keyboard("{Escape}");
    await user.click(
      screen.getByRole("button", { name: "Link only: extra-build" }),
    );
    expect(envGroupLinkMock).toHaveBeenCalledWith("evg-ws-avail", "bds-git-1", {
      deployMode: "NO_DEPLOY",
      groupName: "extra-build",
      target: { kind: "buildSource", name: "shared-api" },
      triggers: null,
    });
  });

  // w1/m700: "Save only" saves and starts nothing; "Save and rebuild" saves
  // and starts one build in the same call, and says so in Render's words
  // (`Rce`, w4/793).
  it.each([
    ["Save only", "save_only", false, undefined],
    ["Save and rebuild", "rebuild", true, "Triggering a build."],
  ])("%s saves with %s", async (choice, mode, builds, description) => {
    envSaveMock.mockResolvedValueOnce({
      refreshFailed: false,
      rolledOut: builds,
      rolloutError: null,
      buildId: null,
    });
    const user = userEvent.setup();
    renderTab(<BuildSourceEnvironmentTab />);
    await user.click(await editVars());
    await replaceSavedValue(
      user,
      screen.getByRole("textbox", { name: "Value for API_TOKEN" }),
      "fake-token",
    );
    await user.click(
      screen.getByRole("button", { name: "Environment save options" }),
    );
    await user.click(screen.getByRole("menuitem", { name: choice }));
    await waitFor(() => expect(envSaveMock).toHaveBeenCalledTimes(1));
    expect(envSaveMock).toHaveBeenCalledWith(
      "bds-git-1",
      { envVars: [{ key: "API_TOKEN", value: "fake-token" }], secretFiles: [] },
      mode,
    );
    expect(toastSuccess).toHaveBeenCalledWith(
      "Updated environment variables for this build source.",
      { description },
    );
  });

  // w4/793: a build the server refused after the save stood reads as
  // Render's warning, kept until dismissed, with no retry beside the editor.
  it("warns that Save and rebuild saved but started no build", async () => {
    envSaveMock.mockResolvedValueOnce({
      refreshFailed: false,
      rolledOut: false,
      rolloutError: "workspace billing enforcement is active",
      buildId: null,
    });
    const user = userEvent.setup();
    renderTab(<BuildSourceEnvironmentTab />);
    await user.click(await editVars());
    await replaceSavedValue(
      user,
      screen.getByRole("textbox", { name: "Value for API_TOKEN" }),
      "fake-token",
    );
    await user.click(
      screen.getByRole("button", { name: "Environment save options" }),
    );
    await user.click(
      screen.getByRole("menuitem", { name: "Save and rebuild" }),
    );
    await waitFor(() =>
      expect(toastWarning).toHaveBeenCalledWith(
        "Updated environment variables for this build source.",
        {
          description:
            "We weren't able to trigger a build. Workspace billing enforcement is active",
          duration: Infinity,
          closeButton: true,
        },
      ),
    );
    expect(toastSuccess).not.toHaveBeenCalled();
    expect(toastError).not.toHaveBeenCalled();
    expect(await editVars()).toBeInTheDocument();
    expect(
      screen.queryByRole("button", { name: "Retry rollout" }),
    ).not.toBeInTheDocument();
  });

  // w1/208: Render's build source "Save and rebuild" opens the build it
  // started (`JO`); "Save only" opens nothing, and neither does a build that
  // did not start.
  it.each([
    [
      "Save and rebuild",
      true,
      "bld-1",
      "/build-sources/bds-git-1/builds/bld-1",
    ],
    ["Save and rebuild", false, null, "/"],
    ["Save only", false, null, "/"],
  ])(
    "%s (started %s) lands on its build or stays",
    async (choice, builds, buildId, landing) => {
      envSaveMock.mockResolvedValueOnce({
        refreshFailed: false,
        rolledOut: builds,
        rolloutError: null,
        buildId,
      });
      const user = userEvent.setup();
      const { router } = renderTab(<BuildSourceEnvironmentTab />);
      await user.click(await editVars());
      await replaceSavedValue(
        user,
        screen.getByRole("textbox", { name: "Value for API_TOKEN" }),
        "fake-token",
      );
      await user.click(
        screen.getByRole("button", { name: "Environment save options" }),
      );
      await user.click(screen.getByRole("menuitem", { name: choice }));
      await waitFor(() => expect(envSaveMock).toHaveBeenCalledTimes(1));
      if (buildId) {
        expect(await screen.findByTestId("build-route")).toBeInTheDocument();
      } else {
        expect(await editVars()).toBeInTheDocument();
        await act(async () => {
          await new Promise((resolve) => setTimeout(resolve, 0));
        });
      }
      expect(router.state.location.pathname).toBe(landing);
    },
  );

  // w1/207: a saved value is shown in its row while editing, through the
  // build source's own audited reveal, as Render's build source editor does.
  it("shows a saved value in Edit through the build source's reveal", async () => {
    revealEnvMock.mockClear();
    const user = userEvent.setup();
    renderTab(<BuildSourceEnvironmentTab />);
    await user.click(await editVars());
    const value = screen.getByRole("textbox", { name: "Value for API_TOKEN" });
    expect(value).toHaveValue("");
    await user.click(screen.getByRole("button", { name: "Reveal API_TOKEN" }));
    await waitFor(() => expect(value).toHaveValue("secret-val"));
    expect(revealEnvMock).toHaveBeenCalledExactlyOnceWith("API_TOKEN");
  });

  // w1/255: Copy and a saved file's name load through the same reveals, each
  // from its own card's Edit (w35/m1085).
  it("copies a value and loads a file through the build source's reveals", async () => {
    revealEnvMock.mockClear();
    revealFileMock.mockClear();
    const user = userEvent.setup();
    renderTab(<BuildSourceEnvironmentTab />);
    await user.click(await editVars());
    const writeText = vi.spyOn(navigator.clipboard, "writeText");
    await user.click(screen.getByRole("button", { name: "Copy API_TOKEN" }));
    await waitFor(() => expect(writeText).toHaveBeenCalledWith("secret-val"));
    expect(revealEnvMock).toHaveBeenCalledExactlyOnceWith("API_TOKEN");

    await user.click(await editFiles());
    await user.click(screen.getByRole("textbox", { name: "File name" }));
    await waitFor(() =>
      expect(revealFileMock).toHaveBeenCalledExactlyOnceWith("cert.pem"),
    );
  });

  // A build source's builds get no OIDC token (ADR116 D12), so its tab
  // never recommends OIDC, whatever it holds, and reads no provider list
  // (w1/m701).
  it("never recommends OIDC", async () => {
    vi.mocked(useOidcRecommendedProviders).mockReturnValue({
      providers: ["openai", "anthropic", "aws", "gcp"],
      loading: false,
    });
    const user = userEvent.setup();
    renderTab(<BuildSourceEnvironmentTab />);
    await user.click(await editVars());
    const value = screen.getByRole("textbox", { name: "Value for API_TOKEN" });
    await loadSavedValue(user, value);
    await user.clear(value);
    await user.paste(FAKE.openai);
    expect(value).toHaveValue(FAKE.openai);
    expect(
      screen.queryByText("Use OIDC for more secure authentication"),
    ).toBeNull();
    for (const args of vi.mocked(useOidcRecommendedProviders).mock.calls) {
      expect(args).toEqual([true]);
    }
  });

  // Render's "Link and rebuild" opens the build it started and names the
  // build source in its toast (w4/773).
  it("opens the build Link and rebuild started", async () => {
    realGroupMutations.on = true;
    const user = userEvent.setup();
    const { router } = renderTab(<BuildSourceEnvironmentTab />);
    await user.click(
      await screen.findByRole("button", {
        name: "More ways to link extra-build",
      }),
    );
    await user.click(
      screen.getByRole("menuitem", { name: "Link and rebuild" }),
    );

    expect(await screen.findByTestId("build-route")).toBeInTheDocument();
    expect(router.state.location.pathname).toBe(
      "/build-sources/bds-git-1/builds/bld-1",
    );
    expect(graphQLMutate).toHaveBeenCalledWith({
      variables: {
        id: "evg-ws-avail",
        serviceId: "bds-git-1",
        deployMode: "BUILD_AND_DEPLOY",
      },
    });
    expect(toastSuccess).toHaveBeenCalledWith(
      "Linked extra-build to this build source.",
      { description: "Triggering a build." },
    );
  });

  // A build the server refused after the link stood reads as Render's
  // "Linked … We weren't able to trigger a build. <reason>" and opens nothing
  // (w4/777).
  it("warns that Link and rebuild linked but started no build", async () => {
    realGroupMutations.on = true;
    graphQLMutate.mockResolvedValueOnce({
      data: {
        linkEnvGroup: {
          deployId: null,
          buildId: null,
          rolloutError: "workspace billing enforcement is active",
        },
      },
    } as never);
    const user = userEvent.setup();
    const { router } = renderTab(<BuildSourceEnvironmentTab />);
    await user.click(
      await screen.findByRole("button", {
        name: "More ways to link extra-build",
      }),
    );
    await user.click(
      screen.getByRole("menuitem", { name: "Link and rebuild" }),
    );

    await waitFor(() =>
      expect(toastWarning).toHaveBeenCalledWith(
        "Linked extra-build to this build source.",
        {
          description:
            "We weren't able to trigger a build. Workspace billing enforcement is active",
          duration: Infinity,
          closeButton: true,
        },
      ),
    );
    expect(toastSuccess).not.toHaveBeenCalled();
    expect(router.state.location.pathname).toBe("/");
  });

  // w4/771: Render saves a build source's variables as `<name>.env` and its
  // toast names the file.
  it("downloads <build source name>.env and names the file in its toast", async () => {
    const user = userEvent.setup();
    renderTab(<BuildSourceEnvironmentTab />);
    await user.click(await screen.findByRole("button", { name: "Export" }));
    await user.click(screen.getByRole("menuitem", { name: "Download .env" }));
    await waitFor(() =>
      expect(toastSuccess).toHaveBeenCalledWith("Downloaded shared-api.env"),
    );
    expect(downloadTextFile).toHaveBeenCalledWith(
      "shared-api.env",
      "API_TOKEN=secret-val\n",
    );
  });

  it("gates environment group linking for viewers (canCreate: false)", async () => {
    capabilitiesState.canCreate = false;
    renderTab(<BuildSourceEnvironmentTab />);
    expect(
      await screen.findByRole("button", { name: "Link only: extra-build" }),
    ).toBeDisabled();
    expect(
      screen.getByRole("button", { name: /Unlink shared-build/i }),
    ).toBeDisabled();
  });

  // The tab's frame draws the editor's cards as the tab lays them out, with
  // the build source's own lists once an earlier visit cached them (w1/211).
  it("draws the build source's own cards and lists in its tab frame", async () => {
    const { unmount } = renderTab(<BuildSourceEnvironmentTab />);
    await screen.findByText("API_TOKEN");
    const region = document.querySelector('[data-region="build-environment"]')!;
    const ready = {
      note: region.querySelector("p")!.textContent,
      descriptions: [
        ...region.querySelectorAll('[data-slot="card-description"]'),
      ]
        .slice(0, 2)
        .map((description) => description.textContent),
    };
    unmount();

    vi.mocked(useCachedEnvironmentFrame).mockReturnValue({ env: 1, files: 0 });
    const frame = render(<BuildSourceEnvironmentTabSkeleton />).container;
    const cards = [...frame.querySelectorAll("[data-env-card-skeleton]")];
    expect({
      note: frame.querySelector("p")!.textContent,
      descriptions: cards.map(
        (card) =>
          card.querySelector('[data-slot="card-description"]')!.textContent,
      ),
    }).toEqual(ready);
    expect(cards[0].querySelectorAll("[data-env-row-skeleton]")).toHaveLength(
      1,
    );
    expect(cards[1].querySelector("[data-env-empty-skeleton]")).not.toBeNull();
    expect(cards[1].querySelector('[data-slot="card-action"]')).toBeNull();
  });

  // While the workspace's groups load, the Build-time card draws the tab
  // frame's lists, one linked group and one to link in the ready rows'
  // geometry, so it keeps its height when they arrive (w1/210).
  it("draws the frame's group lists while the groups load", async () => {
    envGroupsLoading.on = true;
    const { unmount } = renderTab(<BuildSourceEnvironmentTab />);
    await screen.findByText("API_TOKEN");
    const card = document.querySelector('[data-region="build-env-groups"]')!;
    const lists = card.querySelector<HTMLElement>(
      '[data-env-groups-skeleton="buildSource"]',
    )!;
    const html = lists.outerHTML;
    const skeletonRows = [
      ...lists.querySelectorAll<HTMLElement>("[data-env-group-row-skeleton]"),
    ];
    const loading = {
      rows: skeletonRows.map((row) => row.className),
      details: skeletonRows.map((row) => row.children[0].className),
      names: skeletonRows.map((row) => row.children[0].children[0].className),
    };
    // Unlink, and the Link control on the build source's "Link only".
    expect(skeletonRows[0]).toHaveTextContent("LinkedUnlink");
    expect(skeletonRows[1]).toHaveTextContent("Link only");
    unmount();

    const frame = render(<BuildSourceEnvironmentTabSkeleton />).container;
    expect(frame.querySelector("[data-env-groups-skeleton]")!.outerHTML).toBe(
      html,
    );
    frame.remove();

    envGroupsLoading.on = false;
    renderTab(<BuildSourceEnvironmentTab />);
    await screen.findByText("shared-build");
    const rows = [
      ...document.querySelectorAll('[data-region="build-env-groups"] li'),
    ];
    expect({
      rows: rows.map((row) => row.className),
      details: rows.map((row) => row.children[0].className),
      names: rows.map((row) => row.children[0].children[0].className),
    }).toEqual(loading);
  });

  it("redirects image build sources away from /environment", async () => {
    const { router } = renderTab(<BuildSourceEnvironmentTab />, {
      ...GIT_SOURCE,
      id: "bds-img-1",
      kind: "image",
      dataCenter: null,
      git: null,
      image: {
        ownerId: "tea-1",
        imageUrl: "nginx:1.27",
        registryCredentialId: null,
      },
    });
    expect(await screen.findByTestId("detail-route")).toBeInTheDocument();
    expect(router.state.location.pathname).toBe("/build-sources/bds-img-1");
  });

  // w3-routine/227: BuildSourceLayout renders only h1 + tab links with no tab
  // h2, so top-level cards start at h2 and sub-sections at h3 (matching
  // BuildSourceServicesTab).
  it("renders Environment tab sections at h2 and env-group sub-lists at h3 with no h4 skip", async () => {
    renderTab(<BuildSourceEnvironmentTab />);
    await screen.findByText("API_TOKEN");

    expect(
      screen
        .getAllByRole("heading", { level: 2 })
        .map((heading) => heading.textContent),
    ).toEqual([
      "Environment Variables",
      "Secret Files",
      "Build-time Environment Groups",
    ]);
    expect(
      screen
        .getAllByRole("heading", { level: 3 })
        .map((heading) => heading.textContent),
    ).toEqual(["Linked (1)", "Available to link (1)"]);
    expect(screen.queryAllByRole("heading", { level: 4 })).toEqual([]);
  });

  it("matches h2 card headings in BuildSourceEnvironmentTabSkeleton", () => {
    const { container } = render(<BuildSourceEnvironmentTabSkeleton />);
    expect(
      [...container.querySelectorAll('[data-slot="card-title"]')].map(
        (el) => el.tagName,
      ),
    ).toEqual(["H2", "H2", "H2"]);
  });
});

describe("BuildSourceSettingsTab (w2/m614/t006)", () => {
  it("submits updateBuildSource without region and blocks delete while services are linked", async () => {
    updateMock.mockResolvedValue({ ...GIT_SOURCE, name: "renamed-api" });
    const user = userEvent.setup();
    renderTab(<BuildSourceSettingsTab />);

    const nameInput = await screen.findByLabelText("Name");
    // Its data center, read-only, where it showed the git region (w10/m1021).
    expect(
      screen.getByText("Data center").nextElementSibling,
    ).toHaveTextContent("Falkenstein, Germany");
    await user.clear(nameInput);
    await user.type(nameInput, "renamed-api");

    await user.click(screen.getByRole("button", { name: "Save changes" }));
    expect(updateMock).toHaveBeenCalledWith(
      expect.objectContaining({
        id: "bds-git-1",
        name: "renamed-api",
        git: expect.objectContaining({
          repoUrl: "https://github.com/acme/shared-api",
          branch: "main",
          runtime: "node",
        }),
      }),
    );
    // Region is immutable on git sources and must not be sent.
    expect(updateMock.mock.calls[0][0].git).not.toHaveProperty("region");

    // Delete is blocked while api-web is linked.
    expect(
      screen.getByTestId("delete-blocked-linked-services"),
    ).toHaveTextContent("api-web");
    expect(
      screen.getByRole("button", { name: "Delete Build Source" }),
    ).toBeDisabled();
  });

  // w2/m863: Render looks a branch up before it saves one, refuses one the
  // repository lacks, and saves the repository's spelling.
  it("refuses a branch the repository lacks, then saves the repository's spelling", async () => {
    updateMock.mockResolvedValue({ ...GIT_SOURCE });
    checkBranchMock
      .mockResolvedValueOnce({ status: "missing" })
      .mockResolvedValueOnce({ status: "found", name: "release" });
    const user = userEvent.setup();
    renderTab(<BuildSourceSettingsTab />);

    const branch = await screen.findByLabelText("Branch");
    await user.clear(branch);
    await user.type(branch, "nope");
    await user.click(screen.getByRole("button", { name: "Save changes" }));

    expect(
      await screen.findByText(
        "Branch not found in this repository. Choose another branch.",
      ),
    ).toHaveAttribute("id", "bds-settings-branch-error");
    expect(branch).toHaveAttribute("aria-invalid", "true");
    expect(checkBranchMock).toHaveBeenCalledWith(
      "https://github.com/acme/shared-api",
      "nope",
      undefined,
    );
    expect(updateMock).not.toHaveBeenCalled();
    expect(screen.getByRole("button", { name: "Save changes" })).toBeDisabled();

    await user.clear(branch);
    await user.type(branch, "Release");
    await user.click(screen.getByRole("button", { name: "Save changes" }));
    await waitFor(() =>
      expect(updateMock).toHaveBeenCalledWith(
        expect.objectContaining({
          git: expect.objectContaining({ branch: "release" }),
        }),
      ),
    );
  });

  it("looks up no branch a save leaves as it was", async () => {
    updateMock.mockResolvedValue({ ...GIT_SOURCE, name: "renamed-api" });
    const user = userEvent.setup();
    renderTab(<BuildSourceSettingsTab />);
    const nameInput = await screen.findByLabelText("Name");
    await user.clear(nameInput);
    await user.type(nameInput, "renamed-api");
    await user.click(screen.getByRole("button", { name: "Save changes" }));
    await waitFor(() => expect(updateMock).toHaveBeenCalledTimes(1));
    expect(checkBranchMock).not.toHaveBeenCalled();
  });

  it("requires sudo phrase confirmation and deletes cleanly once unlinked", async () => {
    const user = userEvent.setup();
    const { router } = renderTab(<BuildSourceSettingsTab />, {
      ...GIT_SOURCE,
      serviceLinks: [],
    });

    await user.click(
      await screen.findByRole("button", { name: "Delete Build Source" }),
    );
    const input = await screen.findByLabelText("Sudo Command");
    const confirmButtons = screen.getAllByRole("button", {
      name: "Delete Build Source",
    });
    const confirmButton = confirmButtons.at(-1)!;
    expect(confirmButton).toBeDisabled();

    await user.type(input, "sudo delete build source shared-api");
    expect(confirmButton).not.toBeDisabled();
    await user.click(confirmButton);

    expect(removeMock).toHaveBeenCalledWith("bds-git-1", "shared-api");
    expect(await screen.findByTestId("list-route")).toBeInTheDocument();
    expect(router.state.location.pathname).toBe("/build-sources");
  });

  it("shows inline BUILD_SOURCE_NAME_TAKEN error and disables saving while taken", async () => {
    updateState.nameTaken = true;
    renderTab(<BuildSourceSettingsTab />);

    expect(
      await screen.findByText(
        'A build source named "shared-api" already exists in this workspace.',
      ),
    ).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Save changes" })).toBeDisabled();
  });

  it("updates Docker image build sources without git fields", async () => {
    const user = userEvent.setup();
    const imageSource: BuildSourceView = {
      ...GIT_SOURCE,
      id: "bds-img-1",
      name: "nginx-base",
      kind: "image",
      dataCenter: null,
      git: null,
      image: {
        ownerId: "tea-1",
        imageUrl: "ghcr.io/acme/nginx:1.27",
        registryCredentialId: null,
      },
      serviceLinks: [],
    };
    updateMock.mockResolvedValue({
      ...imageSource,
      image: {
        ownerId: "tea-1",
        imageUrl: "ghcr.io/acme/nginx:1.28",
        registryCredentialId: null,
      },
    });
    renderTab(<BuildSourceSettingsTab />, imageSource);

    // An editable image field reads "Image URL", as Render's image inputs
    // do, beside the git source's "Repository URL" (w1/234).
    const imageInput = await screen.findByLabelText("Image URL");
    await user.clear(imageInput);
    await user.type(imageInput, "ghcr.io/acme/nginx:1.28");
    await user.click(screen.getByRole("button", { name: "Save changes" }));

    expect(updateMock).toHaveBeenCalledWith(
      expect.objectContaining({
        id: "bds-img-1",
        image: {
          imageUrl: "ghcr.io/acme/nginx:1.28",
          registryCredentialId: "",
        },
      }),
    );
  });

  it("sends explicit empty strings when clearing optional native git fields", async () => {
    const user = userEvent.setup();
    const nativeSource: BuildSourceView = {
      ...GIT_SOURCE,
      git: {
        ...GIT_SOURCE.git!,
        branch: "dev",
        runtime: "node",
        buildCommand: "echo custom-build",
        rootDir: "examples/hello-go",
        dockerfilePath: null,
        dockerContext: null,
        registryCredentialId: null,
      },
    };
    updateMock.mockResolvedValue({
      ...nativeSource,
      git: {
        ...nativeSource.git!,
        branch: "main",
        buildCommand: null,
        rootDir: null,
      },
    });
    renderTab(<BuildSourceSettingsTab />, nativeSource);

    await user.clear(await screen.findByLabelText("Branch"));
    await user.clear(screen.getByLabelText("Build Command"));
    await user.clear(screen.getByLabelText("Root Directory"));
    await user.click(screen.getByRole("button", { name: "Save changes" }));
    const dialog = await screen.findByRole("dialog", {
      name: "Verify Settings",
    });
    await user.click(
      within(dialog).getByRole("button", { name: "Update Fields" }),
    );

    expect(updateMock).toHaveBeenCalledTimes(1);
    const vars = updateMock.mock.calls[0][0];
    expect(vars.git).toMatchObject({
      repoUrl: "https://github.com/acme/shared-api",
      branch: "",
      runtime: "node",
      buildCommand: "",
      rootDir: "",
    });
    expect(vars.git).not.toHaveProperty("dockerfilePath");
    expect(vars.git).not.toHaveProperty("dockerContext");
    expect(vars.git).not.toHaveProperty("registryCredentialId");
    expect(vars.git).not.toHaveProperty("region");

    expect(screen.getByLabelText("Branch")).toHaveValue("main");
    expect(screen.getByLabelText("Build Command")).toHaveValue("");
    expect(screen.getByLabelText("Root Directory")).toHaveValue("");
  });

  it("sends explicit empty strings when clearing optional Docker git fields", async () => {
    const user = userEvent.setup();
    const dockerSource: BuildSourceView = {
      ...GIT_SOURCE,
      git: {
        ...GIT_SOURCE.git!,
        branch: "dev",
        runtime: "docker",
        buildCommand: null,
        rootDir: "examples/hello-go",
        dockerfilePath: "./Dockerfile.custom",
        dockerContext: "subctx",
        registryCredentialId: "rgc-1",
      },
    };
    updateMock.mockResolvedValue({
      ...dockerSource,
      git: {
        ...dockerSource.git!,
        branch: "main",
        rootDir: null,
        dockerfilePath: null,
        dockerContext: ".",
      },
    });
    renderTab(<BuildSourceSettingsTab />, dockerSource);

    await user.clear(await screen.findByLabelText("Branch"));
    await user.clear(screen.getByLabelText("Dockerfile Path"));
    await user.clear(screen.getByLabelText("Docker Build Context Directory"));
    await user.clear(screen.getByLabelText("Root Directory"));
    await user.click(screen.getByRole("button", { name: "Save changes" }));
    const dialog = await screen.findByRole("dialog", {
      name: "Verify Settings",
    });
    await user.click(
      within(dialog).getByRole("button", { name: "Update Fields" }),
    );

    expect(updateMock).toHaveBeenCalledTimes(1);
    const vars = updateMock.mock.calls[0][0];
    expect(vars.git).toMatchObject({
      repoUrl: "https://github.com/acme/shared-api",
      branch: "",
      runtime: "docker",
      rootDir: "",
      dockerfilePath: "",
      dockerContext: "",
      registryCredentialId: "rgc-1",
    });
    expect(vars.git).not.toHaveProperty("buildCommand");
    expect(vars.git).not.toHaveProperty("region");

    expect(screen.getByLabelText("Branch")).toHaveValue("main");
    expect(screen.getByLabelText("Dockerfile Path")).toHaveValue("");
    expect(screen.getByLabelText("Docker Build Context Directory")).toHaveValue(
      ".",
    );
    expect(screen.getByLabelText("Root Directory")).toHaveValue("");
  });

  it("sends only the target runtime's fields when switching between node and docker", async () => {
    const user = userEvent.setup();
    const nativeSource: BuildSourceView = {
      ...GIT_SOURCE,
      git: {
        ...GIT_SOURCE.git!,
        branch: "dev",
        runtime: "node",
        buildCommand: "echo custom-build",
        rootDir: "examples/hello-go",
        dockerfilePath: null,
        dockerContext: null,
        registryCredentialId: null,
      },
    };
    updateMock.mockResolvedValue({
      ...nativeSource,
      git: {
        ...nativeSource.git!,
        branch: "main",
        runtime: "docker",
        buildCommand: null,
        rootDir: null,
        dockerfilePath: null,
        dockerContext: ".",
      },
    });
    const first = renderTab(<BuildSourceSettingsTab />, nativeSource);

    await user.click(await screen.findByRole("combobox", { name: "Runtime" }));
    await user.click(screen.getByRole("option", { name: "Docker" }));
    await user.clear(screen.getByLabelText("Branch"));
    await user.clear(screen.getByLabelText("Root Directory"));
    await user.click(screen.getByRole("button", { name: "Save changes" }));
    const dockerDialog = await screen.findByRole("dialog", {
      name: "Verify Settings",
    });
    await user.click(
      within(dockerDialog).getByRole("button", { name: "Update Fields" }),
    );

    expect(updateMock).toHaveBeenCalledTimes(1);
    const toDockerGit = updateMock.mock.calls[0][0].git;
    expect(toDockerGit).toMatchObject({
      runtime: "docker",
      branch: "",
      rootDir: "",
      dockerfilePath: "",
      dockerContext: "",
      registryCredentialId: "",
    });
    expect(toDockerGit).not.toHaveProperty("buildCommand");
    first.unmount();

    updateMock.mockReset();
    const dockerSource: BuildSourceView = {
      ...GIT_SOURCE,
      git: {
        ...GIT_SOURCE.git!,
        branch: "dev",
        runtime: "docker",
        buildCommand: null,
        rootDir: "examples/hello-go",
        dockerfilePath: "./Dockerfile.custom",
        dockerContext: "subctx",
        registryCredentialId: "rgc-1",
      },
    };
    updateMock.mockResolvedValue({
      ...dockerSource,
      git: {
        ...dockerSource.git!,
        branch: "main",
        runtime: "node",
        buildCommand: null,
        rootDir: null,
        dockerfilePath: null,
        dockerContext: null,
        registryCredentialId: null,
      },
    });
    renderTab(<BuildSourceSettingsTab />, dockerSource);

    await user.click(await screen.findByRole("combobox", { name: "Runtime" }));
    await user.click(screen.getByRole("option", { name: "Node" }));
    await user.clear(screen.getByLabelText("Branch"));
    await user.clear(screen.getByLabelText("Root Directory"));
    await user.click(screen.getByRole("button", { name: "Save changes" }));
    const nodeDialog = await screen.findByRole("dialog", {
      name: "Verify Settings",
    });
    await user.click(
      within(nodeDialog).getByRole("button", { name: "Update Fields" }),
    );

    expect(updateMock).toHaveBeenCalledTimes(1);
    const toNodeGit = updateMock.mock.calls[0][0].git;
    expect(toNodeGit).toMatchObject({
      runtime: "node",
      branch: "",
      rootDir: "",
      buildCommand: "",
    });
    expect(toNodeGit).not.toHaveProperty("dockerfilePath");
    expect(toNodeGit).not.toHaveProperty("dockerContext");
    expect(toNodeGit).not.toHaveProperty("registryCredentialId");
  });

  // w3-routine/227: BuildSourceLayout has no tab h2, so Settings cards start
  // at h2 with no h3 skip.
  it("renders Identity & Scope, Build Configuration, and Danger Zone as h2 headings with no h3 skip", async () => {
    renderTab(<BuildSourceSettingsTab />);
    await screen.findByLabelText("Name");

    expect(
      screen
        .getAllByRole("heading", { level: 2 })
        .map((heading) => heading.textContent),
    ).toEqual(["Identity & Scope", "Build Configuration", "Danger Zone"]);
    expect(screen.queryAllByRole("heading", { level: 3 })).toEqual([]);
  });

  // w35/m1081: changing Root Directory on a git build source opens Render's
  // Verify Settings dialog and saves root-relative fields in one write.
  it("opens Verify Settings for a native build source and saves rootDir + buildCommand together", async () => {
    const user = userEvent.setup();
    updateMock.mockResolvedValue({
      ...GIT_SOURCE,
      git: {
        ...GIT_SOURCE.git!,
        rootDir: "packages/api",
        buildCommand: "pnpm build",
      },
    });
    renderTab(<BuildSourceSettingsTab />);

    const rootInput = await screen.findByLabelText("Root Directory");
    await user.type(rootInput, "packages/api");
    await user.click(screen.getByRole("button", { name: "Save changes" }));

    expect(updateMock).not.toHaveBeenCalled();
    const dialog = await screen.findByRole("dialog", {
      name: "Verify Settings",
    });
    expect(
      within(dialog).getByTestId("artifactSourceRootDir-modal-content"),
    ).toBeInTheDocument();
    expect(
      within(dialog).getByText(
        "The settings below are relative to the root directory. Please review and update your settings as required.",
      ),
    ).toBeInTheDocument();
    expect(within(dialog).getByLabelText("Root Directory")).toHaveValue(
      "packages/api",
    );
    expect(within(dialog).getByLabelText("Build Command")).toHaveValue(
      "npm run build",
    );
    expect(within(dialog).getByText("packages/api/ $")).toBeInTheDocument();
    expect(
      within(dialog).queryByLabelText("Dockerfile Path"),
    ).not.toBeInTheDocument();
    expect(
      within(dialog).queryByLabelText("Start Command"),
    ).not.toBeInTheDocument();

    const modalBuild = within(dialog).getByLabelText("Build Command");
    await user.clear(modalBuild);
    await user.type(modalBuild, "pnpm build");
    await user.click(
      within(dialog).getByRole("button", { name: "Update Fields" }),
    );

    expect(updateMock).toHaveBeenCalledTimes(1);
    expect(updateMock.mock.calls[0][0].git).toMatchObject({
      rootDir: "packages/api",
      buildCommand: "pnpm build",
    });
  });

  it("opens Verify Settings for a Docker build source and saves nothing when canceled", async () => {
    const user = userEvent.setup();
    const dockerSource: BuildSourceView = {
      ...GIT_SOURCE,
      git: {
        ...GIT_SOURCE.git!,
        runtime: "docker",
        buildCommand: null,
        rootDir: null,
        dockerfilePath: "Dockerfile",
        dockerContext: ".",
      },
    };
    updateMock.mockResolvedValue({
      ...dockerSource,
      git: {
        ...dockerSource.git!,
        rootDir: "services/api",
        dockerfilePath: "Dockerfile.prod",
        dockerContext: "ctx",
      },
    });
    renderTab(<BuildSourceSettingsTab />, dockerSource);

    await user.type(
      await screen.findByLabelText("Root Directory"),
      "services/api",
    );
    await user.click(screen.getByRole("button", { name: "Save changes" }));

    const dialog = await screen.findByRole("dialog", {
      name: "Verify Settings",
    });
    expect(within(dialog).getByLabelText("Dockerfile Path")).toHaveValue(
      "Dockerfile",
    );
    expect(
      within(dialog).getByLabelText("Docker Build Context Directory"),
    ).toHaveValue(".");
    expect(
      within(dialog).queryByLabelText("Build Command"),
    ).not.toBeInTheDocument();
    expect(
      within(dialog).queryByLabelText("Docker Command"),
    ).not.toBeInTheDocument();

    // Closing via Cancel saves nothing.
    await user.click(within(dialog).getByRole("button", { name: "Cancel" }));
    expect(updateMock).not.toHaveBeenCalled();

    // Reopen, edit both Docker fields, and confirm with Update Fields.
    await user.click(screen.getByRole("button", { name: "Save changes" }));
    const reopened = await screen.findByRole("dialog", {
      name: "Verify Settings",
    });
    const dfInput = within(reopened).getByLabelText("Dockerfile Path");
    await user.clear(dfInput);
    await user.type(dfInput, "../bad");
    expect(
      within(reopened).getByRole("button", { name: "Update Fields" }),
    ).toBeDisabled();

    await user.clear(dfInput);
    await user.type(dfInput, "Dockerfile.prod");
    const ctxInput = within(reopened).getByLabelText(
      "Docker Build Context Directory",
    );
    await user.clear(ctxInput);
    await user.type(ctxInput, "ctx");
    await user.click(
      within(reopened).getByRole("button", { name: "Update Fields" }),
    );

    expect(updateMock).toHaveBeenCalledTimes(1);
    expect(updateMock.mock.calls[0][0].git).toMatchObject({
      rootDir: "services/api",
      dockerfilePath: "Dockerfile.prod",
      dockerContext: "ctx",
    });
  });
});
