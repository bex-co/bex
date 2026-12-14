import { beforeEach, describe, expect, it, vi } from "vitest";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import {
  RouterProvider,
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
} from "@tanstack/react-router";
import { mockCapabilities } from "@/test/mocks/capabilities";
import { mockWorkspaceContext } from "@/test/mocks/workspace";
import {
  toResourceSnapshot,
  type ResourceActionInput,
} from "@/features/capabilities/lib/resource-actions";
import type { BuildSourceView } from "@/features/build-sources/types";
import { BuildSourceDetailContext } from "../build-source-detail-context";
import { BuildSourceServicesTab } from "../build-source-services-tab";

const {
  apolloQuery,
  triggerMock,
  toastSuccess,
  toastError,
  toastInfo,
  servicesState,
  buildsState,
  deployRowsState,
} = vi.hoisted(() => ({
  apolloQuery: vi.fn(),
  triggerMock: vi.fn(),
  toastSuccess: vi.fn(),
  toastError: vi.fn(),
  toastInfo: vi.fn(),
  servicesState: {
    services: [] as Array<{
      id: string;
      name: string;
      type: string;
      dataCenter: { id: string; name: string };
      autoDeploy: boolean;
      suspended: boolean;
      manuallySuspended?: boolean;
      billingSuspended?: boolean;
      crashLoopSuspended?: boolean;
    }>,
  },
  buildsState: {
    builds: [] as Array<{
      id: string;
      buildSourceId: string;
      status: string;
      succeeded: boolean;
      commitId: string | null;
      commitUrl: string | null;
      imageRef: string | null;
      imageSha: string | null;
      createdAt: string | null;
    }>,
    loading: false,
    error: undefined as Error | undefined,
    refetch: vi.fn(),
  },
  deployRowsState: {
    rows: [
      { action: "deploy", outcome: "allowed", reason: null, precondition: null },
    ] as ResourceActionInput[],
  },
}));

vi.mock("sonner", () => ({
  toast: {
    success: toastSuccess,
    error: toastError,
    info: toastInfo,
    warning: vi.fn(),
  },
}));

vi.mock("@apollo/client/react", () => ({
  useApolloClient: () => ({
    query: apolloQuery,
    refetchQueries: vi.fn(async () => []),
  }),
  useMutation: () => [vi.fn(), { loading: false }],
  useQuery: () => ({
    data: undefined,
    loading: false,
    error: undefined,
    refetch: vi.fn(async () => ({})),
  }),
}));

vi.mock("@/features/workspaces/context/hooks", () =>
  mockWorkspaceContext("tea-1"),
);

vi.mock("@/features/capabilities/hooks/use-capabilities", () => ({
  useCapabilities: () => mockCapabilities(),
}));

vi.mock("@/features/capabilities/hooks/use-resource-actions", () => ({
  useDeployActions: (serviceId: string | null) =>
    serviceId === null
      ? { status: "checking" as const, refresh: vi.fn() }
      : {
          status: "ready" as const,
          snapshot: toResourceSnapshot("tea-1", serviceId, deployRowsState.rows),
          refresh: vi.fn(),
        },
}));

vi.mock("@/features/services/hooks/use-services", () => ({
  useServices: () => ({ services: servicesState.services }),
}));

vi.mock("@/features/services/hooks/use-build-sources", () => ({
  useBuildSourceBuilds: () => buildsState,
}));

vi.mock("@/features/services/hooks/use-trigger-deploy", () => ({
  useTriggerDeploy: () => ({
    deploying: false,
    trigger: triggerMock,
    restart: vi.fn(),
  }),
}));

vi.mock("@/features/build-sources/hooks/use-link-services", () => ({
  useLinkServicesToBuildSource: () => vi.fn(),
}));

const BASE_SOURCE: BuildSourceView = {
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
    buildCommand: "npm ci && npm run build",
    rootDir: null,
    dockerfilePath: null,
    dockerContext: null,
    registryCredentialId: null,
    buildFilter: null,
  },
  image: null,
  serviceLinks: [{ id: "srv-linked", name: "api-web" }],
  latestBuild: {
    id: "bld-latest-1",
    status: "succeeded",
    createdAt: "2026-12-10T10:00:00Z",
    updatedAt: "2026-12-10T10:05:00Z",
  },
  createdAt: "2026-12-01T00:00:00Z",
  updatedAt: "2026-12-10T10:05:00Z",
  cursor: "bds-git-1",
};

function renderServicesTab(source: BuildSourceView = BASE_SOURCE) {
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
          <BuildSourceServicesTab />
        </BuildSourceDetailContext.Provider>
      ),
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
      path: "/services/$serviceId/deploys",
      component: () => null,
    }),
    createRoute({
      getParentRoute: () => rootRoute,
      path: "/services/$serviceId/deploys/$deployId",
      component: () => null,
    }),
    createRoute({
      getParentRoute: () => rootRoute,
      path: "/static/$serviceId/deploys",
      component: () => null,
    }),
    createRoute({
      getParentRoute: () => rootRoute,
      path: "/static/$serviceId/deploys/$deployId",
      component: () => null,
    }),
    createRoute({
      getParentRoute: () => rootRoute,
      path: "/workspace/settings",
      component: () => null,
    }),
  ];
  const router = createRouter({
    routeTree: rootRoute.addChildren(routes),
    history: createMemoryHistory({ initialEntries: ["/"] }),
    context: { client: {} as never, session: null },
  });
  return {
    router,
    ...render(<RouterProvider router={router} />),
  };
}

function answerApollo(opts: {
  policy: "wait" | "override";
  inProgressDeployId?: string | null;
  deployRows?: ResourceActionInput[];
}) {
  apolloQuery.mockImplementation(
    async (req: {
      query: { definitions: Array<{ name?: { value: string } }> };
    }) => {
      const name = req.query.definitions[0]?.name?.value;
      if (name === "WorkspaceOverlappingDeployPolicy") {
        return {
          data: {
            workspace: {
              id: "tea-1",
              overlappingDeployPolicy: opts.policy,
            },
          },
        };
      }
      if (name === "Deploys") {
        return {
          data: {
            deploys: opts.inProgressDeployId
              ? [{ id: opts.inProgressDeployId }]
              : [],
          },
        };
      }
      if (name === "DeployActions") {
        return {
          data: {
            deployActions: opts.deployRows ?? deployRowsState.rows,
          },
        };
      }
      return { data: {} };
    },
  );
}

beforeEach(() => {
  vi.clearAllMocks();
  deployRowsState.rows = [
    { action: "deploy", outcome: "allowed", reason: null, precondition: null },
  ];
  servicesState.services = [
    {
      id: "srv-linked",
      name: "api-web",
      type: "web_service",
      dataCenter: { id: "fsn1", name: "Falkenstein, Germany" },
      autoDeploy: true,
      suspended: false,
    },
  ];
  buildsState.builds = [
    {
      id: "bld-latest-1",
      buildSourceId: "bds-git-1",
      status: "succeeded",
      succeeded: true,
      commitId: "abcdef1234567890",
      commitUrl: null,
      imageRef: null,
      imageSha: null,
      createdAt: "2026-12-10T10:00:00Z",
    },
    {
      id: "bld-older-2",
      buildSourceId: "bds-git-1",
      status: "succeeded",
      succeeded: true,
      commitId: "1122334455667788",
      commitUrl: null,
      imageRef: null,
      imageSha: null,
      createdAt: "2026-12-09T10:00:00Z",
    },
  ];
  buildsState.loading = false;
  buildsState.error = undefined;
  answerApollo({ policy: "wait", inProgressDeployId: null });
});

describe("BuildSourceServicesTab deploy-to-service actions (w35/m1082)", () => {
  it("opens 'Cancel in-progress deploy?' under Override with an in-progress deploy; Never mind sends nothing and Confirm deploys latest build", async () => {
    answerApollo({ policy: "override", inProgressDeployId: "dep-running-1" });
    triggerMock.mockResolvedValue("dep-new-1");
    const user = userEvent.setup();
    renderServicesTab();

    await user.click(
      await screen.findByRole("button", { name: "Actions for api-web" }),
    );
    await user.click(
      screen.getByRole("menuitem", { name: "Deploy latest build" }),
    );

    const dialog = await screen.findByRole("alertdialog");
    expect(dialog).toHaveTextContent("Cancel in-progress deploy?");
    expect(dialog).toHaveTextContent(
      "Another deploy is in progress. Triggering a new deploy will cancel the in-progress deploy.",
    );
    expect(dialog).toHaveTextContent(
      "To instead wait for the in-progress deploy to complete, you can change your workspace's overlapping deploy policy.",
    );
    expect(
      within(dialog).getByRole("link", { name: "deploy" }),
    ).toHaveAttribute("href", "/services/srv-linked/deploys/dep-running-1");
    expect(
      within(dialog).getByRole("link", { name: "overlapping deploy policy" }),
    ).toHaveAttribute("href", "/workspace/settings#overlapping-deploy-policy");
    expect(triggerMock).not.toHaveBeenCalled();

    // Never mind sends nothing.
    await user.click(
      within(dialog).getByRole("button", { name: "Never mind" }),
    );
    expect(screen.queryByRole("alertdialog")).not.toBeInTheDocument();
    expect(triggerMock).not.toHaveBeenCalled();

    // Opening again and clicking Confirm dispatches the deploy and toasts View deploy.
    await user.click(
      screen.getByRole("button", { name: "Actions for api-web" }),
    );
    await user.click(
      screen.getByRole("menuitem", { name: "Deploy latest build" }),
    );
    await user.click(
      within(await screen.findByRole("alertdialog")).getByRole("button", {
        name: "Confirm",
      }),
    );

    await waitFor(() =>
      expect(triggerMock).toHaveBeenCalledExactlyOnceWith("srv-linked", {
        buildId: "bld-latest-1",
        toastOnlyFailure: true,
        onViewDeploys: expect.any(Function),
      }),
    );
    expect(toastSuccess).toHaveBeenCalledWith(
      "Deploying the build to api-web.",
      expect.objectContaining({
        action: expect.objectContaining({ label: "View deploy" }),
      }),
    );
  });

  it("opens 'Cancel in-progress deploy?' under Override when deploying a specific build, and Never mind sends nothing", async () => {
    answerApollo({ policy: "override", inProgressDeployId: "dep-running-2" });
    triggerMock.mockResolvedValue("dep-specific-1");
    const user = userEvent.setup();
    renderServicesTab();

    await user.click(
      await screen.findByRole("button", { name: "Actions for api-web" }),
    );
    await user.click(
      screen.getByRole("menuitem", { name: "Deploy a specific build…" }),
    );

    const picker = await screen.findByRole("alertdialog");
    expect(picker).toHaveTextContent("Deploy a specific build to api-web.");
    await user.click(within(picker).getByRole("button", { name: /bld-older-2/ }));
    await user.click(
      within(picker).getByRole("button", { name: "Deploy build" }),
    );

    const overrideDialog = await screen.findByRole("alertdialog");
    expect(overrideDialog).toHaveTextContent("Cancel in-progress deploy?");
    expect(triggerMock).not.toHaveBeenCalled();

    await user.click(
      within(overrideDialog).getByRole("button", { name: "Never mind" }),
    );
    expect(screen.queryByRole("alertdialog")).not.toBeInTheDocument();
    expect(triggerMock).not.toHaveBeenCalled();

    // Confirming dispatches the chosen build id.
    await user.click(
      screen.getByRole("button", { name: "Actions for api-web" }),
    );
    await user.click(
      screen.getByRole("menuitem", { name: "Deploy a specific build…" }),
    );
    const picker2 = await screen.findByRole("alertdialog");
    await user.click(
      within(picker2).getByRole("button", { name: /bld-older-2/ }),
    );
    await user.click(
      within(picker2).getByRole("button", { name: "Deploy build" }),
    );
    await user.click(
      within(await screen.findByRole("alertdialog")).getByRole("button", {
        name: "Confirm",
      }),
    );

    await waitFor(() =>
      expect(triggerMock).toHaveBeenCalledExactlyOnceWith("srv-linked", {
        buildId: "bld-older-2",
        toastOnlyFailure: true,
        onViewDeploys: expect.any(Function),
      }),
    );
  });

  it.each([
    ["wait", "dep-running-1"],
    ["override", null],
  ] as const)(
    "deploys without confirmation under %s with inProgress=%s",
    async (policy, inProgressDeployId) => {
      answerApollo({ policy, inProgressDeployId });
      triggerMock.mockResolvedValue("dep-direct-1");
      const user = userEvent.setup();
      renderServicesTab();

      await user.click(
        await screen.findByRole("button", { name: "Actions for api-web" }),
      );
      await user.click(
        screen.getByRole("menuitem", { name: "Deploy latest build" }),
      );

      await waitFor(() =>
        expect(triggerMock).toHaveBeenCalledExactlyOnceWith("srv-linked", {
          buildId: "bld-latest-1",
          toastOnlyFailure: true,
          onViewDeploys: expect.any(Function),
        }),
      );
      expect(screen.queryByRole("alertdialog")).not.toBeInTheDocument();
    },
  );

  it("disables both deploy items when the Build Source has no builds yet", async () => {
    const user = userEvent.setup();
    renderServicesTab({ ...BASE_SOURCE, latestBuild: null });

    await user.click(
      await screen.findByRole("button", { name: "Actions for api-web" }),
    );
    const latest = screen.getByRole("menuitem", {
      name: "Deploy latest build",
    });
    const specific = screen.getByRole("menuitem", {
      name: "Deploy a specific build…",
    });
    expect(latest).toHaveAttribute("aria-disabled", "true");
    expect(specific).toHaveAttribute("aria-disabled", "true");
    await user.hover(latest);
    expect(await screen.findByRole("tooltip")).toHaveTextContent(
      "This Build Source has no builds to deploy.",
    );
    await user.click(latest);
    expect(triggerMock).not.toHaveBeenCalled();
  });

  it.each([
    ["in_progress", "The latest build is still in progress."],
    [
      "failed",
      "The latest build can't be deployed. Deploy a specific build instead.",
    ],
  ] as const)(
    "disables Deploy latest build when latest build is %s while keeping Deploy a specific build enabled",
    async (status, expectedTooltip) => {
      const user = userEvent.setup();
      renderServicesTab({
        ...BASE_SOURCE,
        latestBuild: { ...BASE_SOURCE.latestBuild!, status },
      });

      await user.click(
        await screen.findByRole("button", { name: "Actions for api-web" }),
      );
      const latest = screen.getByRole("menuitem", {
        name: "Deploy latest build",
      });
      const specific = screen.getByRole("menuitem", {
        name: "Deploy a specific build…",
      });
      expect(latest).toHaveAttribute("aria-disabled", "true");
      expect(specific).not.toHaveAttribute("aria-disabled", "true");
      await user.hover(latest);
      expect(await screen.findByRole("tooltip")).toHaveTextContent(
        expectedTooltip,
      );
    },
  );

  it("disables both items with Render's suspension reason when the linked service is suspended", async () => {
    servicesState.services = [
      {
        id: "srv-linked",
        name: "api-web",
        type: "web_service",
        dataCenter: { id: "fsn1", name: "Falkenstein, Germany" },
        autoDeploy: true,
        suspended: true,
        manuallySuspended: true,
      },
    ];
    const user = userEvent.setup();
    renderServicesTab();

    await user.click(
      await screen.findByRole("button", { name: "Actions for api-web" }),
    );
    const latest = screen.getByRole("menuitem", {
      name: "Deploy latest build",
    });
    const specific = screen.getByRole("menuitem", {
      name: "Deploy a specific build…",
    });
    expect(latest).toHaveAttribute("aria-disabled", "true");
    expect(specific).toHaveAttribute("aria-disabled", "true");
    await user.hover(latest);
    expect(await screen.findByRole("tooltip")).toHaveTextContent(
      "Resume this service to deploy a build to it.",
    );
  });

  it("refuses dispatch when the fresh deploy permission check denies after Confirm", async () => {
    answerApollo({
      policy: "override",
      inProgressDeployId: "dep-running-1",
      deployRows: [
        {
          action: "deploy",
          outcome: "denied",
          reason: "insufficient_permission",
          precondition: null,
        },
      ],
    });
    const user = userEvent.setup();
    renderServicesTab();

    await user.click(
      await screen.findByRole("button", { name: "Actions for api-web" }),
    );
    await user.click(
      screen.getByRole("menuitem", { name: "Deploy latest build" }),
    );
    await user.click(
      within(await screen.findByRole("alertdialog")).getByRole("button", {
        name: "Confirm",
      }),
    );

    await waitFor(() => expect(toastError).toHaveBeenCalledOnce());
    expect(triggerMock).not.toHaveBeenCalled();
  });
});
