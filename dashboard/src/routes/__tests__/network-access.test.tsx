import type { ReactNode } from "react";
import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import {
  RouterProvider,
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
  type RouteComponent,
} from "@tanstack/react-router";
import Cookies from "js-cookie";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";
import { mockCapabilities } from "@/test/mocks/capabilities";
import { NetworkAccessPageSkeleton } from "@/features/workspaces/components/network-access-skeleton";
import { INBOUND_IP_RULES_DOCS_URL } from "@/features/workspaces/hooks/use-network-access-skeleton-state";
import {
  WORKSPACE_SHAPE_KEY,
  getPersistedWorkspaceShape,
  persistWorkspaceShape,
  workspaceShape,
  type WorkspaceShape,
} from "@/features/workspaces/lib/selection";
import type { WorkspaceView } from "@/features/workspaces/types";
import { WorkspaceIpAllowListDocument } from "@/graphql/definitions";
import { Route } from "../network-access";

const workspaceState: {
  currentWorkspace: WorkspaceView | null;
  currentWorkspaceId: string | null;
  persistedWorkspaceShape: WorkspaceShape | null;
  workspaces: WorkspaceView[];
  loading: boolean;
} = {
  currentWorkspace: null,
  currentWorkspaceId: null,
  persistedWorkspaceShape: null,
  workspaces: [],
  loading: false,
};

vi.mock("@/features/workspaces/context/hooks", () => ({
  useWorkspace: () => workspaceState,
}));

vi.mock("@/common/components/dashboard-layout", () => ({
  DashboardLayout: ({ children }: { children: ReactNode }) => (
    <main>{children}</main>
  ),
}));

vi.mock("@/features/workspaces/components/workspace-ip-rules-card", () => ({
  WorkspaceIPRulesCard: ({
    workspace,
    onChangePlan,
  }: {
    workspace: WorkspaceView;
    onChangePlan: () => void;
  }) => (
    <div data-testid="workspace-ip-rules-card">
      Inbound IP rules card {workspace.id}
      <button type="button" onClick={onChangePlan}>
        Upgrade from IP rules
      </button>
    </div>
  ),
}));

const scaleWorkspace: WorkspaceView = {
  id: "tea-scale",
  name: "acme",
  slug: "acme",
  plan: "scale",
  role: "admin",
  createdAt: null,
  requireTwoFactor: false,
  requireGoogleLogin: false,
  organization: null,
  primary: false,
  privacy: null,
};

const hobbyWorkspace: WorkspaceView = {
  ...scaleWorkspace,
  id: "tea-hobby",
  plan: "hobby",
};

async function renderAt(component: RouteComponent = Route.options.component!) {
  const rootRoute = createRootRoute();
  const networkAccessRoute = createRoute({
    getParentRoute: () => rootRoute,
    path: "/network-access",
    component,
  });
  const planRoute = createRoute({
    getParentRoute: () => rootRoute,
    path: "/billing/update-plan",
    component: () => <p>Change plan page</p>,
  });
  const router = createRouter({
    routeTree: rootRoute.addChildren([networkAccessRoute, planRoute]),
    history: createMemoryHistory({ initialEntries: ["/network-access"] }),
    context: { client: {} as never, session: null },
  });
  await router.load();
  return { ...render(<RouterProvider router={router} />), router };
}

beforeEach(() => {
  workspaceState.currentWorkspace = scaleWorkspace;
  workspaceState.currentWorkspaceId = scaleWorkspace.id;
  workspaceState.persistedWorkspaceShape = null;
  workspaceState.workspaces = [scaleWorkspace];
  workspaceState.loading = false;
  vi.mocked(useCapabilities).mockReturnValue(mockCapabilities());
  Cookies.remove(WORKSPACE_SHAPE_KEY, { path: "/" });
});

describe("NetworkAccessPage (w3/155)", () => {
  it("renders Render's title, description, docs link and the workspace IP rules card", async () => {
    await renderAt();

    expect(
      screen.getByRole("heading", { level: 1, name: "Network Access" }),
    ).toBeInTheDocument();
    expect(
      screen.getByText(
        "Manage network access for your infrastructure hosted on bex.",
      ),
    ).toBeInTheDocument();
    const docs = screen.getByRole("link", { name: "Read the docs" });
    expect(docs).toHaveAttribute("href", INBOUND_IP_RULES_DOCS_URL);
    expect(docs).toHaveAttribute("target", "_blank");
    expect(docs).toHaveAttribute("rel", "noreferrer");

    const card = screen.getByTestId("workspace-ip-rules-card");
    expect(card).toHaveTextContent("Inbound IP rules card tea-scale");
    expect(card.closest("section")).toHaveAttribute("id", "inbound-ip-rules");
  });

  it("opens Render's plan page on Scale and returns to /network-access", async () => {
    const user = userEvent.setup();
    const { router } = await renderAt();

    await user.click(
      screen.getByRole("button", { name: "Upgrade from IP rules" }),
    );

    expect(await screen.findByText("Change plan page")).toBeInTheDocument();
    expect(router.state.location.search).toEqual({
      plan: "organization",
      next: "/network-access",
    });
  });

  it("renders the matching skeleton while the workspace loads", async () => {
    workspaceState.currentWorkspace = null;
    workspaceState.loading = true;
    const { container } = await renderAt();

    expect(
      container.querySelector('[data-skeleton-region="inbound-ip-rules"]'),
    ).not.toBeNull();
    expect(
      screen.getByTestId("workspace-ip-rules-skeleton"),
    ).toHaveAttribute("data-variant", "editor");
  });

  it("prefetches the workspace's IP allow list in its loader", async () => {
    const query = vi.fn().mockResolvedValue({ data: null });
    const loader = Route.options.loader as unknown as (args: {
      context: { client: { query: typeof query }; workspaceId: string | null };
      cause: "enter" | "preload" | "stay";
    }) => Promise<unknown> | undefined;

    await loader({
      context: { client: { query }, workspaceId: "tea-scale" },
      cause: "enter",
    });
    expect(query).toHaveBeenCalledWith({
      query: WorkspaceIpAllowListDocument,
      variables: { id: "tea-scale" },
      fetchPolicy: "network-only",
      errorPolicy: "all",
    });

    query.mockClear();
    expect(
      loader({
        context: { client: { query }, workspaceId: null },
        cause: "enter",
      }),
    ).toBeUndefined();
    expect(query).not.toHaveBeenCalled();
  });
});

describe("NetworkAccessPageSkeleton (w3/155)", () => {
  it.each([
    ["an Admin on Scale", scaleWorkspace, { canManage: true }, "editor"],
    [
      "a Developer on Scale",
      scaleWorkspace,
      { role: "DEVELOPER", canManage: false },
      "read-only",
    ],
    [
      "an Admin on Hobby",
      hobbyWorkspace,
      { canManage: true },
      "read-only",
    ],
    [
      "a Developer on Hobby",
      hobbyWorkspace,
      { role: "DEVELOPER", canManage: false },
      "read-only",
    ],
    [
      "an Admin while capabilities load",
      scaleWorkspace,
      { canManage: false, loading: true, loaded: false },
      "editor",
    ],
  ] as const)(
    "matches the ready header and card variant for %s",
    async (_who, workspace, caps, variant) => {
      workspaceState.currentWorkspace = workspace;
      workspaceState.currentWorkspaceId = workspace.id;
      workspaceState.workspaces = [workspace];
      vi.mocked(useCapabilities).mockReturnValue(mockCapabilities(caps));

      const { container } = await renderAt(NetworkAccessPageSkeleton);
      const root = container.querySelector(
        '[data-route-skeleton="network-access"]',
      );
      expect(root).not.toBeNull();
      expect(root).toHaveTextContent("Network Access");
      expect(root).toHaveTextContent(
        "Manage network access for your infrastructure hosted on bex.",
      );
      expect(root).toHaveTextContent("Read the docs");
      expect(
        root?.querySelector('[data-skeleton-region="inbound-ip-rules"]'),
      ).not.toBeNull();
      expect(
        root?.querySelector('[data-testid="workspace-ip-rules-skeleton"]'),
      ).toHaveAttribute("data-variant", variant);
    },
  );

  it("uses the persisted workspace shape on a cold load before workspaces arrive", async () => {
    persistWorkspaceShape(
      hobbyWorkspace.id,
      workspaceShape(hobbyWorkspace, [hobbyWorkspace]),
    );
    workspaceState.currentWorkspace = null;
    workspaceState.currentWorkspaceId = hobbyWorkspace.id;
    workspaceState.persistedWorkspaceShape = getPersistedWorkspaceShape(
      hobbyWorkspace.id,
    );
    workspaceState.workspaces = [];

    const { container } = await renderAt(NetworkAccessPageSkeleton);
    expect(
      container.querySelector('[data-testid="workspace-ip-rules-skeleton"]'),
    ).toHaveAttribute("data-variant", "read-only");
  });

  // w3-routine/229: mutating bex.selectedWorkspaceShape in document.cookie
  // between SSR and client hydration must not alter the initial client render.
  it("ignores a bex.selectedWorkspaceShape cookie written after SSR (w3-routine/229)", async () => {
    workspaceState.currentWorkspace = null;
    workspaceState.currentWorkspaceId = hobbyWorkspace.id;
    workspaceState.persistedWorkspaceShape = null;
    workspaceState.workspaces = [];
    persistWorkspaceShape(
      hobbyWorkspace.id,
      workspaceShape(hobbyWorkspace, [hobbyWorkspace]),
    );

    const { container } = await renderAt(NetworkAccessPageSkeleton);
    expect(
      container.querySelector('[data-testid="workspace-ip-rules-skeleton"]'),
    ).toHaveAttribute("data-variant", "editor");
  });

  it("keeps the SSR-captured shape even if document.cookie is cleared before hydration (w3-routine/229)", async () => {
    workspaceState.currentWorkspace = null;
    workspaceState.currentWorkspaceId = hobbyWorkspace.id;
    workspaceState.persistedWorkspaceShape = workspaceShape(hobbyWorkspace, [
      hobbyWorkspace,
    ]);
    workspaceState.workspaces = [];
    Cookies.remove(WORKSPACE_SHAPE_KEY, { path: "/" });

    const { container } = await renderAt(NetworkAccessPageSkeleton);
    expect(
      container.querySelector('[data-testid="workspace-ip-rules-skeleton"]'),
    ).toHaveAttribute("data-variant", "read-only");
  });
});
