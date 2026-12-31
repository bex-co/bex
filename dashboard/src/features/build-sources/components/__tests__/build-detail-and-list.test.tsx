import { beforeEach, describe, expect, it, vi } from "vitest";
import { act, render, screen } from "@testing-library/react";
import { useReducer } from "react";
import userEvent from "@testing-library/user-event";
import { pressLoadMore } from "@/test/press";
import {
  RouterProvider,
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
} from "@tanstack/react-router";
import { LOGS_REASON, mockCapabilities } from "@/test/mocks/capabilities";
import type {
  BuildSourceBuildView,
  BuildSourceView,
} from "@/features/build-sources/types";
import { BuildSourceDetailContext } from "../build-source-detail-context";
import { BuildSourceBuildsTab } from "../build-source-builds-tab";
import { BuildDetailPage } from "../build-detail-page";
import { usePipelineMinutesExceeded } from "@/features/usage/hooks/use-pipeline-minutes-exceeded";
import { useDownloadLogs } from "@/features/logs/hooks/use-download-logs";

const buildsListState = vi.hoisted(() => ({
  builds: [] as BuildSourceBuildView[],
  loading: false,
  loadingMore: false,
  hasMore: false,
  error: undefined as Error | undefined,
  loadMore: vi.fn(async () => undefined),
  refetch: vi.fn(async () => []),
}));

const singleBuildState = vi.hoisted(() => ({
  build: null as BuildSourceBuildView | null,
  loading: false,
  error: undefined as Error | undefined,
  notFound: false,
  refetch: vi.fn(async () => null),
}));

const buildLogsCalls = vi.hoisted(() => [] as Array<Record<string, unknown>>);
const capabilitiesState = vi.hoisted(() => ({
  canCreate: true,
  canViewLogs: true,
}));

let redrawBuilds: () => void;
vi.mock("@/features/build-sources/hooks/use-build-source-builds", () => ({
  useBuildSourceBuilds: () => {
    [, redrawBuilds] = useReducer((draws: number) => draws + 1, 0);
    return buildsListState;
  },
  useBuildSourceBuild: () => singleBuildState,
}));
// The Commits section reads its own commits (build-commits.test.tsx); here it
// stands for itself with the branch it reads.
vi.mock("@/features/build-sources/components/build-commits", () => ({
  BuildCommits: ({ branch }: { branch: string }) => (
    <section data-testid="build-commits">{branch}</section>
  ),
}));
vi.mock("@/features/build-sources/hooks/use-build-logs", () => ({
  useBuildLogs: (opts: Record<string, unknown>) => {
    buildLogsCalls.push(opts);
    return {
      lines: [
        {
          key: "log-1",
          id: "log-1",
          timestamp: "2026-11-24T02:00:05Z",
          message: "==> Build succeeded 🎉",
          resource: "bds-git-1",
          type: "build",
          instance: "bld-1",
          level: "info",
        },
      ],
      loading: false,
      error: undefined,
      buildStoreUnavailable: false,
      buildLiveStatus: "open",
      hasMore: false,
      loadingOlder: false,
      loadOlder: vi.fn(),
    };
  },
}));
vi.mock("@/features/services/hooks/use-services", () => ({
  useServices: () => ({
    services: [
      { id: "srv-1", name: "api-web" },
      { id: "srv-2", name: "jobs-worker" },
    ],
  }),
}));
vi.mock("@/features/capabilities/hooks/use-capabilities", () => ({
  useCapabilities: () =>
    mockCapabilities({
      canCreate: capabilitiesState.canCreate,
      canViewLogs: capabilitiesState.canViewLogs,
    }),
}));

const GIT_SOURCE: BuildSourceView = {
  id: "bds-git-1",
  name: "shared-api",
  ownerId: "tea-1",
  projectId: null,
  kind: "git",
  dataCenter: { id: "fsn1", name: "Falkenstein, Germany" },
  git: {
    repoUrl: "https://github.com/acme/shared-api",
    branch: "main",
    runtime: "go",
    buildCommand: "go build .",
    rootDir: null,
    dockerfilePath: null,
    dockerContext: null,
    registryCredentialId: null,
    buildFilter: null,
  },
  image: null,
  serviceLinks: [{ id: "srv-1", name: "api-web" }],
  latestBuild: null,
  createdAt: "2026-11-23T00:00:00Z",
  updatedAt: "2026-11-24T00:00:00Z",
  cursor: "bds-git-1",
};

const BUILD_ROW: BuildSourceBuildView = {
  id: "bld-1",
  buildSourceId: "bds-git-1",
  status: "succeeded",
  succeeded: true,
  commitId: "abcdef1234567890",
  commitUrl: "https://github.com/acme/shared-api/commit/abcdef1234567890",
  runtime: "go",
  buildStartedAt: "2026-11-24T02:00:00Z",
  buildFinishedAt: "2026-11-24T02:01:30Z",
  imageRef: "registry.bex.internal/tea-1/bds-git-1:bld-1",
  imageSha: "sha256:1234567890abcdef1234567890abcdef",
  registryCredentialId: null,
  deploys: [
    {
      serviceId: "srv-1",
      deployId: "dep-10",
      serviceName: "api-web",
      serviceType: "web_service",
      createdAt: "2026-11-24T02:02:00Z",
      triggerType: "new_commit",
      triggerUserAgent: null,
    },
  ],
  skippedServices: [{ serviceId: "srv-2", reason: "suspended" }],
  createdAt: "2026-11-24T02:00:00Z",
  updatedAt: "2026-11-24T02:01:30Z",
  cursor: "dep-1",
};

function renderWithContext(
  ui: React.ReactNode,
  source: BuildSourceView = GIT_SOURCE,
  buildLatestCommit = vi.fn(),
) {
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
            buildLatestCommit,
            buildingLatestCommit: false,
          }}
        >
          {ui}
        </BuildSourceDetailContext.Provider>
      ),
    }),
    createRoute({
      getParentRoute: () => rootRoute,
      path: "/build-sources/$buildSourceId",
      component: () => null,
    }),
    createRoute({
      getParentRoute: () => rootRoute,
      path: "/build-sources/$buildSourceId/builds/$buildId",
      component: () => null,
    }),
    createRoute({
      getParentRoute: () => rootRoute,
      path: "/services/$serviceId",
      component: () => null,
    }),
    createRoute({
      getParentRoute: () => rootRoute,
      path: "/services/$serviceId/deploys/$deployId",
      component: () => null,
    }),
  ];
  const router = createRouter({
    routeTree: rootRoute.addChildren(routes),
    history: createMemoryHistory({ initialEntries: ["/"] }),
    context: { client: {} as never, session: null },
  });
  return render(<RouterProvider router={router} />);
}

beforeEach(() => {
  vi.clearAllMocks();
  buildsListState.builds = [];
  buildsListState.loading = false;
  buildsListState.loadingMore = false;
  buildsListState.hasMore = false;
  buildsListState.error = undefined;
  singleBuildState.build = null;
  singleBuildState.loading = false;
  singleBuildState.error = undefined;
  singleBuildState.notFound = false;
  buildLogsCalls.length = 0;
  capabilitiesState.canCreate = true;
  capabilitiesState.canViewLogs = true;
});

describe("BuildSourceBuildsTab & BuildDetailPage (w2/m614/t003-t004)", () => {
  it("lists builds with status, commit link, deploys count, and paginates via Load more", async () => {
    buildsListState.builds = [BUILD_ROW];
    buildsListState.hasMore = true;
    const user = userEvent.setup();
    renderWithContext(<BuildSourceBuildsTab />);

    const buildLinks = await screen.findAllByRole("link", { name: "bld-1" });
    expect(buildLinks[0]).toHaveAttribute(
      "href",
      "/build-sources/bds-git-1/builds/bld-1",
    );
    expect(screen.getAllByText("Succeeded").length).toBeGreaterThan(0);
    expect(screen.getAllByText("1 deploy").length).toBeGreaterThan(0);

    await user.click(screen.getByRole("button", { name: "Load more builds" }));
    expect(buildsListState.loadMore).toHaveBeenCalledTimes(1);
  });

  it("takes the keyboard to the first build that came after Load more (w3-routine/343)", async () => {
    buildsListState.builds = [BUILD_ROW];
    buildsListState.hasMore = true;
    renderWithContext(<BuildSourceBuildsTab />);
    await pressLoadMore(
      userEvent.setup(),
      await screen.findByRole("button", { name: "Load more builds" }),
      {
        reads: () => {
          buildsListState.loadingMore = true;
          act(() => redrawBuilds());
        },
        arrives: () => {
          buildsListState.loadingMore = false;
          buildsListState.hasMore = false;
          buildsListState.builds = [BUILD_ROW, { ...BUILD_ROW, id: "bld-2" }];
          act(() => redrawBuilds());
        },
      },
    );
    // The table's row: jsdom draws the phone's cards too.
    expect(screen.getAllByRole("link", { name: "bld-2" })[0]).toHaveFocus();
  });

  // w3/108: the empty state's Build latest commit follows the header's Manual
  // Build, disabled with Render's notice while the workspace's pipeline
  // minutes are spent (w2/m862).
  it.each([
    [false, true],
    [true, false],
  ])(
    "gates the empty state's Build latest commit on spent pipeline minutes (spent=%s)",
    async (spent, enabled) => {
      vi.mocked(usePipelineMinutesExceeded).mockReturnValue(spent);
      const buildLatestCommit = vi.fn();
      const user = userEvent.setup();
      renderWithContext(
        <BuildSourceBuildsTab />,
        GIT_SOURCE,
        buildLatestCommit,
      );

      const button = await screen.findByRole("button", {
        name: "Build latest commit",
      });
      await user.click(button);
      if (enabled) {
        expect(button).toBeEnabled();
        expect(buildLatestCommit).toHaveBeenCalledOnce();
        return;
      }
      expect(button).toBeDisabled();
      expect(buildLatestCommit).not.toHaveBeenCalled();
      await user.hover(button.parentElement!);
      expect(await screen.findByRole("tooltip")).toHaveTextContent(
        "You’ve used up the maximum number of pipeline minutes specified by your spend limit.Learn more.",
      );
    },
  );

  it("renders Build Detail with Linked Services, skippedServices, and build-scoped logs", async () => {
    singleBuildState.build = BUILD_ROW;
    renderWithContext(
      <BuildDetailPage buildSourceId="bds-git-1" buildId="bld-1" />,
    );

    expect(
      await screen.findByRole("heading", { name: "bld-1" }),
    ).toBeInTheDocument();
    // w2/091: Render's Linked Services row, its service linking to the
    // service and its trigger in Render's words.
    expect(
      screen.getByRole("heading", { name: "Linked Services" }),
    ).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "api-web" })).toHaveAttribute(
      "href",
      "/services/srv-1",
    );
    expect(screen.getByText("Auto-Deploy")).toBeInTheDocument();
    expect(screen.getByTestId("build-skipped-services")).toHaveTextContent(
      "jobs-worker",
    );
    // The runtime by its Settings label (w3-routine/356).
    expect(screen.getByText("Runtime").parentElement).toHaveTextContent(
      "RuntimeGo",
    );
    expect(buildLogsCalls.at(-1)).toMatchObject({
      buildSourceId: "bds-git-1",
      buildId: "bld-1",
      followBuild: false,
    });
    // w2/m862: Render's Commits, of the source's branch.
    expect(screen.getByTestId("build-commits")).toHaveTextContent("main");
  });

  // w4/m885: Render's build drawer offers Download logs: this build's lines,
  // a minute before its creation to two hours after, in a file named for the
  // build source, the commit and the build's creation.
  it("offers Download logs of the build's window in its log's Options", async () => {
    const user = userEvent.setup();
    const download = vi.fn();
    vi.mocked(useDownloadLogs).mockReturnValue({
      state: "idle",
      expiredAfterDays: null,
      download,
    });
    singleBuildState.build = BUILD_ROW;
    renderWithContext(
      <BuildDetailPage buildSourceId="bds-git-1" buildId="bld-1" />,
    );
    const options = await screen.findByRole("button", { name: "Log options" });
    expect(vi.mocked(useDownloadLogs).mock.lastCall?.[0]).toEqual({
      retentionResource: "bds-git-1",
      start: "2026-11-24T01:59:00.000Z",
      end: "2026-11-24T04:00:00.000Z",
      fileName: "shared-api-build-abcdef1-2026-11-24-0200.log",
      legs: [{ resource: "bds-git-1", type: "build", build: ["bld-1"] }],
    });
    await user.click(options);
    await user.click(screen.getByRole("menuitem", { name: "Download logs" }));
    expect(download).toHaveBeenCalledOnce();
  });

  it("copies the full artifact reference separately from its digest", async () => {
    const user = userEvent.setup();
    singleBuildState.build = BUILD_ROW;
    renderWithContext(
      <BuildDetailPage buildSourceId="bds-git-1" buildId="bld-1" />,
    );

    await user.click(
      await screen.findByRole("button", { name: "Copy image reference" }),
    );
    expect(await navigator.clipboard.readText()).toBe(BUILD_ROW.imageRef);
    expect(await screen.findByRole("tooltip")).toHaveTextContent("Copied!");

    await user.click(screen.getByRole("button", { name: "Copy image digest" }));
    expect(await navigator.clipboard.readText()).toBe(BUILD_ROW.imageSha);
  });

  it("shows the role reason instead of the log panel to a member without can_view_logs", async () => {
    capabilitiesState.canViewLogs = false;
    singleBuildState.build = BUILD_ROW;
    renderWithContext(
      <BuildDetailPage buildSourceId="bds-git-1" buildId="bld-1" />,
    );

    // The build itself reads through can_view, so its facts still render;
    // only the logs stand replaced by the role's reason (w9/145).
    expect(
      await screen.findByRole("heading", { name: "bld-1" }),
    ).toBeInTheDocument();
    expect(await screen.findByText(LOGS_REASON)).toBeInTheDocument();
    expect(buildLogsCalls).toHaveLength(0);
  });

  it("shows image-build-logs notice instead of querying logs for image sources", async () => {
    singleBuildState.build = {
      ...BUILD_ROW,
      id: "bld-img-1",
      buildSourceId: "bds-img-1",
      commitId: null,
      commitUrl: null,
      runtime: null,
    };
    renderWithContext(
      <BuildDetailPage buildSourceId="bds-img-1" buildId="bld-img-1" />,
      {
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
      },
    );

    expect(
      await screen.findByText(
        "Docker image build sources reuse an existing image and do not produce build logs.",
      ),
    ).toBeInTheDocument();
    expect(buildLogsCalls).toHaveLength(0);
    // Render's Commits tab is disabled for a source with no repository.
    expect(screen.queryByTestId("build-commits")).toBeNull();
  });
});
