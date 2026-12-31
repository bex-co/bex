import { beforeEach, describe, expect, it, vi } from "vitest";
import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import {
  RouterProvider,
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
} from "@tanstack/react-router";
import { ROUTE_SKELETON_MANIFEST } from "@/common/lib/route-skeleton-manifest";
import { mockCapabilities } from "@/test/mocks/capabilities";
import { codedGraphQLError } from "@/test/mocks/apollo";
import type { BuildSourceView } from "@/features/build-sources/types";
import { BuildSourceLayout } from "../build-source-layout";
import { BuildSourceDetailRouteSkeleton } from "../build-source-skeletons";
import { usePipelineMinutesExceeded } from "@/features/usage/hooks/use-pipeline-minutes-exceeded";

const sourceState = vi.hoisted(() => ({
  buildSource: null as BuildSourceView | null,
  loading: false,
  error: undefined as Error | undefined,
  notFound: false,
  refetch: vi.fn(async () => null),
}));

const capabilitiesState = vi.hoisted(() => ({ canCreate: true }));

vi.mock("@/features/build-sources/hooks/use-build-source", () => ({
  useBuildSource: () => sourceState,
}));
const latestState = vi.hoisted(() => ({ build: vi.fn(), busy: false }));
vi.mock("@/features/build-sources/hooks/use-build-latest-commit", () => ({
  useBuildLatestCommit: () => latestState,
}));
vi.mock("@/features/capabilities/hooks/use-capabilities", () => ({
  useCapabilities: () =>
    mockCapabilities({ canCreate: capabilitiesState.canCreate }),
}));
vi.mock("@/features/projects/hooks/use-projects", () => ({
  useProjects: () => ({ projects: [{ id: "prj-1", name: "Core" }] }),
}));
vi.mock("@/features/workspaces/hooks/use-adopt-resource-workspace", () => ({
  useAdoptResourceWorkspace: () => false,
}));
vi.mock("@/common/components/dashboard-layout", () => ({
  DashboardLayout: ({ children }: { children: React.ReactNode }) => (
    <div>{children}</div>
  ),
}));

const GIT_SOURCE: BuildSourceView = {
  id: "bds-git-1",
  name: "shared-backend",
  ownerId: "tea-1",
  projectId: "prj-1",
  kind: "git",
  dataCenter: { id: "fsn1", name: "Falkenstein, Germany" },
  git: {
    repoUrl: "https://github.com/acme/mono",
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
  serviceLinks: [{ id: "srv-1", name: "api" }],
  latestBuild: null,
  createdAt: "2026-11-23T00:00:00Z",
  updatedAt: "2026-11-24T00:00:00Z",
  cursor: "bds-git-1",
};

const IMAGE_SOURCE: BuildSourceView = {
  id: "bds-img-1",
  name: "nginx-base",
  ownerId: "tea-1",
  projectId: null,
  kind: "image",
  dataCenter: null,
  git: null,
  image: {
    ownerId: "tea-1",
    imageUrl: "ghcr.io/acme/nginx:1.27",
    registryCredentialId: null,
  },
  serviceLinks: [],
  latestBuild: null,
  createdAt: "2026-11-23T00:00:00Z",
  updatedAt: "2026-11-24T00:00:00Z",
  cursor: "bds-img-1",
};

function renderLayout(
  buildSourceId: string,
  initialPath = `/build-sources/${buildSourceId}`,
) {
  const rootRoute = createRootRoute();
  const detailRoute = createRoute({
    getParentRoute: () => rootRoute,
    path: "/build-sources/$buildSourceId",
    component: () => <BuildSourceLayout buildSourceId={buildSourceId} />,
  });
  const routes = [
    createRoute({
      getParentRoute: () => rootRoute,
      path: "/build-sources",
      component: () => null,
    }),
    createRoute({
      getParentRoute: () => rootRoute,
      path: "/project/$projectId",
      component: () => null,
    }),
    detailRoute.addChildren([
      createRoute({
        getParentRoute: () => detailRoute,
        path: "/",
        component: () => <div data-testid="outlet-builds">Builds Outlet</div>,
      }),
      createRoute({
        getParentRoute: () => detailRoute,
        path: "/builds/$buildId",
        component: () => (
          <div data-testid="outlet-build-detail">Build Detail Outlet</div>
        ),
      }),
      createRoute({
        getParentRoute: () => detailRoute,
        path: "/services",
        component: () => null,
      }),
      createRoute({
        getParentRoute: () => detailRoute,
        path: "/environment",
        component: () => null,
      }),
      createRoute({
        getParentRoute: () => detailRoute,
        path: "/settings",
        component: () => null,
      }),
    ]),
  ];
  const router = createRouter({
    routeTree: rootRoute.addChildren(routes),
    history: createMemoryHistory({
      initialEntries: [initialPath],
    }),
    context: { client: {} as never, session: null },
  });
  return Object.assign(render(<RouterProvider router={router} />), { router });
}

beforeEach(() => {
  latestState.build = vi.fn();
  latestState.busy = false;
  vi.clearAllMocks();
  sourceState.buildSource = null;
  sourceState.loading = false;
  sourceState.error = undefined;
  sourceState.notFound = false;
  capabilitiesState.canCreate = true;
});

describe("BuildSourceLayout (w2/m614/t001)", () => {
  it("renders git source header, all 4 tabs, and an enabled Manual Build menu", async () => {
    sourceState.buildSource = GIT_SOURCE;
    renderLayout(GIT_SOURCE.id);

    expect(
      await screen.findByRole("heading", { name: "shared-backend" }),
    ).toBeInTheDocument();
    expect(screen.getByText("Git")).toBeInTheDocument();
    expect(screen.getByText("Go")).toBeInTheDocument();
    expect(screen.getByText("Falkenstein, Germany")).toBeInTheDocument();
    expect(screen.getByText("Core")).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Builds" })).toBeInTheDocument();
    expect(screen.getByRole("link", { name: /Services/ })).toBeInTheDocument();
    expect(
      screen.getByRole("link", { name: "Environment" }),
    ).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Settings" })).toBeInTheDocument();
    expect(
      screen.getByRole("button", { name: "Manual Build" }),
    ).not.toBeDisabled();
    expect(screen.getByTestId("outlet-builds")).toBeInTheDocument();
  });

  // w3-routine/356: the header names the runtime as Settings does, and one the
  // picker lacks as bex-api sent it.
  it.each([
    ["python", "Python 3"],
    ["docker", "Docker"],
    ["bun", "bun"],
  ])("names the runtime %s as %s", async (runtime, label) => {
    sourceState.buildSource = {
      ...GIT_SOURCE,
      git: { ...GIT_SOURCE.git!, runtime },
    };
    renderLayout(GIT_SOURCE.id);
    expect(await screen.findByText(label)).toBeInTheDocument();
  });

  // w2/m862: Render's Manual Build menu holds its three entries, and Build
  // latest commit starts the build at once.
  it("offers Render's three Manual Build entries", async () => {
    sourceState.buildSource = GIT_SOURCE;
    const user = userEvent.setup();
    renderLayout(GIT_SOURCE.id);

    await user.click(
      await screen.findByRole("button", { name: "Manual Build" }),
    );
    expect(
      screen.getAllByRole("menuitem").map((item) => item.textContent),
    ).toEqual([
      "Build latest commit",
      "Build a specific commit",
      "Clear build cache & build",
    ]);
    await user.click(
      screen.getByRole("menuitem", { name: "Build latest commit" }),
    );
    expect(latestState.build).toHaveBeenCalledOnce();
  });

  it("hides Manual Build and the Environment tab for Docker image sources", async () => {
    sourceState.buildSource = IMAGE_SOURCE;
    renderLayout(IMAGE_SOURCE.id);

    expect(
      await screen.findByRole("heading", { name: "nginx-base" }),
    ).toBeInTheDocument();
    expect(screen.getByText("Docker image")).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Manual Build" })).toBeNull();
    expect(screen.queryByRole("link", { name: "Environment" })).toBeNull();
    expect(screen.getByRole("link", { name: "Builds" })).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Settings" })).toBeInTheDocument();
  });

  it("disables Manual Build for viewers (canCreate: false)", async () => {
    sourceState.buildSource = GIT_SOURCE;
    capabilitiesState.canCreate = false;
    renderLayout(GIT_SOURCE.id);

    expect(
      await screen.findByRole("button", { name: "Manual Build" }),
    ).toBeDisabled();
  });

  // Render's `pfe` (w3/108): a build source's Manual Build is disabled while
  // the workspace's pipeline minutes are spent, with that notice ahead of the
  // permission's.
  it("disables Manual Build with Render's notice while pipeline minutes are spent", async () => {
    sourceState.buildSource = GIT_SOURCE;
    capabilitiesState.canCreate = false;
    vi.mocked(usePipelineMinutesExceeded).mockReturnValue(true);
    const user = userEvent.setup();
    renderLayout(GIT_SOURCE.id);

    const button = await screen.findByRole("button", { name: "Manual Build" });
    expect(button).toBeDisabled();
    await user.hover(button.parentElement!);
    const notice = await screen.findByRole("tooltip");
    expect(notice).toHaveTextContent(
      "You’ve used up the maximum number of pipeline minutes specified by your spend limit.Learn more.",
    );
    expect(
      within(notice).getByRole("link", { name: "pipeline minutes" }),
    ).toHaveAttribute("href", "/workspace/settings#build-pipeline");
  });

  // w3/m706: Render's build source draws Page not found for a dead id, in
  // place: the URL stays and nothing redirects.
  it("draws Page not found in place for an unknown build source id", async () => {
    sourceState.buildSource = null;
    sourceState.notFound = true;
    sourceState.error = codedGraphQLError("NOT_FOUND", {}, "not found");
    const { router } = renderLayout("bds-missing");

    expect(
      await screen.findByRole("heading", { name: "Page not found" }),
    ).toBeInTheDocument();
    expect(screen.getByText("bds-missing")).toBeInTheDocument();
    expect(screen.getByText(/doesn’t exist\./)).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Return home" })).toHaveAttribute(
      "href",
      "/",
    );
    expect(router.state.location.pathname).toBe("/build-sources/bds-missing");
  });

  // Render's build source names no id when it denies access.
  it("draws Access denied without the id for a refused read", async () => {
    sourceState.buildSource = null;
    sourceState.error = codedGraphQLError("FORBIDDEN", {}, "forbidden");
    renderLayout("bds-foreign");

    expect(
      await screen.findByRole("heading", { name: "Access denied" }),
    ).toBeInTheDocument();
    expect(
      screen.getByText("You don’t have access to this resource."),
    ).toBeInTheDocument();
    expect(screen.queryByText("bds-foreign")).toBeNull();
  });

  it("draws An error occurred, never Page not found, on a network error", async () => {
    sourceState.buildSource = null;
    sourceState.error = new Error("network timeout");
    renderLayout("bds-err");

    expect(
      await screen.findByRole("heading", { name: "An error occurred" }),
    ).toBeInTheDocument();
    expect(screen.getByText(/could not be loaded\./)).toBeInTheDocument();
    expect(screen.queryByText("Page not found")).toBeNull();
  });

  it.each([
    { path: `/build-sources/${GIT_SOURCE.id}`, activeTab: "Builds" },
    {
      path: `/build-sources/${GIT_SOURCE.id}/builds/bld-1`,
      activeTab: "Builds",
    },
    {
      path: `/build-sources/${GIT_SOURCE.id}/services`,
      activeTab: "Services",
    },
    {
      path: `/build-sources/${GIT_SOURCE.id}/environment`,
      activeTab: "Environment",
    },
    {
      path: `/build-sources/${GIT_SOURCE.id}/settings`,
      activeTab: "Settings",
    },
  ])(
    "applies mutually exclusive active and inactive tab classes on $path (w3-routine/205)",
    async ({ path, activeTab }) => {
      sourceState.buildSource = GIT_SOURCE;
      renderLayout(GIT_SOURCE.id, path);

      await screen.findByRole("heading", { name: "shared-backend" });
      const tabs: Array<{ name: string; link: HTMLElement }> = [
        { name: "Builds", link: screen.getByRole("link", { name: "Builds" }) },
        {
          name: "Services",
          link: screen.getByRole("link", { name: /Services/ }),
        },
        {
          name: "Environment",
          link: screen.getByRole("link", { name: "Environment" }),
        },
        {
          name: "Settings",
          link: screen.getByRole("link", { name: "Settings" }),
        },
      ];

      for (const { name, link } of tabs) {
        const tokens = link.className.split(/\s+/).filter(Boolean);
        if (name === activeTab) {
          expect(link).toHaveAttribute("aria-current", "page");
          expect(link).toHaveClass("border-primary", "text-foreground");
          expect(link).not.toHaveClass("border-transparent");
          expect(link).not.toHaveClass("text-muted-foreground");
          expect(tokens.filter((t) => t === "border-primary")).toHaveLength(1);
          expect(tokens.filter((t) => t === "text-foreground")).toHaveLength(1);
        } else {
          expect(link).not.toHaveAttribute("aria-current");
          expect(link).toHaveClass(
            "border-transparent",
            "text-muted-foreground",
            "hover:text-foreground",
          );
          expect(link).not.toHaveClass("border-primary");
          expect(link).not.toHaveClass("text-foreground");
        }
      }
    },
  );

  it("pending skeleton declares all regions in ROUTE_SKELETON_MANIFEST", () => {
    const { container } = render(<BuildSourceDetailRouteSkeleton />);
    const manifest = ROUTE_SKELETON_MANIFEST["/build-sources/$buildSourceId"];
    expect(manifest.kind).toBe("render");
    if (manifest.kind === "render") {
      expect(
        container.querySelector('[data-skeleton-region="detail-tabs"]'),
      ).not.toBeNull();
      expect(
        container.querySelector('[data-skeleton-region="builds-list"]'),
      ).not.toBeNull();
    }
  });
});
