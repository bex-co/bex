import { describe, expect, it, vi } from "vitest";
import { useState, type ReactNode } from "react";
import { render, screen } from "@testing-library/react";
import {
  RouterProvider,
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
  type AnyRoute,
  type RouteComponent,
} from "@tanstack/react-router";
import {
  refusal,
  scriptedClient,
} from "@/features/organizations/__tests__/org-fixtures";
import {
  WorkspaceContext,
  type WorkspaceContextValue,
} from "@/features/workspaces/context/context";
import type { WorkspaceView } from "@/features/workspaces/types";
import { Route as SandboxGroupRoute } from "../sandbox-groups_.$sandboxGroupId";

// w1/227: a link to a sandbox group of another of the user's workspaces
// selects that workspace and opens the group, as a service, database, Key
// Value, environment group, Blueprint or webhook link does; production drew
// "Sandbox group deleted" because the page read the group naming the selected
// workspace, which bex-api answers as not found. A group of a workspace the
// user does not belong to still draws not found or Access denied (w3/m706).
// The route's real loader, useSandboxGroup and useAdoptResourceWorkspace run
// over a client that answers as bex-api does; the selection is real state.

vi.mock("@/common/components/dashboard-layout", () => ({
  DashboardLayout: ({ children }: { children: ReactNode }) => (
    <main>{children}</main>
  ),
}));

const A = "tea-aaaaaaaaaaaaaaaaaaaa";
const B = "tea-bbbbbbbbbbbbbbbbbbbb";
const FOREIGN = "tea-cccccccccccccccccccc";
const MINE = [A, B];

const IN_B = "sbg-b0000000000000000001";
const IN_FOREIGN = "sbg-c0000000000000000001";

function group(id: string, name: string, ownerId: string) {
  return {
    __typename: "SandboxGroup",
    id,
    name,
    region: "oregon",
    isDefault: false,
    environmentId: null,
    concurrencyLimit: 20,
    ownerId,
    createdAt: "2026-12-01T10:00:00Z",
    updatedAt: "2026-12-01T10:00:00Z",
  };
}

const GROUPS: Record<string, ReturnType<typeof group>> = {
  [IN_B]: group(IN_B, "agents", B),
  [IN_FOREIGN]: group(IN_FOREIGN, "theirs", FOREIGN),
};

/** bex-api's sandboxGroup read: a named owner must hold the group; by id
 *  alone it routes to whichever of the caller's workspaces does, and a group
 *  of none of theirs answers `foreign`. */
type Answer = ReturnType<Parameters<typeof scriptedClient>[0][string]>;

function bexApi(
  foreign: () => Answer = () => refusal("SANDBOX_GROUP_NOT_FOUND"),
) {
  return scriptedClient({
    SandboxGroup: (variables) => {
      const found = GROUPS[variables.id as string];
      if (!found) return refusal("SANDBOX_GROUP_NOT_FOUND");
      if (variables.ownerId) {
        return found.ownerId === variables.ownerId
          ? { sandboxGroup: found }
          : refusal("SANDBOX_GROUP_NOT_FOUND");
      }
      return MINE.includes(found.ownerId) ? { sandboxGroup: found } : foreign();
    },
  });
}

function workspace(id: string): WorkspaceView {
  return {
    id,
    name: id,
    slug: id,
    plan: "hobby",
    role: "admin",
  } as WorkspaceView;
}

async function openGroup(id: string, client = bexApi()) {
  const switched: string[] = [];
  function Workspaces({ children }: { children: ReactNode }) {
    const [current, setCurrent] = useState(A);
    const value: WorkspaceContextValue = {
      workspaces: MINE.map(workspace),
      currentWorkspaceId: current,
      currentWorkspace: workspace(current),
      setCurrentWorkspaceId: (next) => {
        switched.push(next);
        setCurrent(next);
      },
      loading: false,
      error: undefined,
      refetch: () => Promise.resolve(),
    };
    return (
      <client.wrapper>
        <WorkspaceContext.Provider value={value}>
          {children}
        </WorkspaceContext.Provider>
      </client.wrapper>
    );
  }

  const rootRoute = createRootRoute();
  // The real loader runs, against this router's context.
  const layoutRoute = createRoute({
    getParentRoute: () => rootRoute,
    path: "/sandbox-groups/$sandboxGroupId",
    component: SandboxGroupRoute.options.component as RouteComponent,
    loader: SandboxGroupRoute.options.loader as never,
  }) as unknown as AnyRoute;
  const indexRoute = createRoute({
    getParentRoute: () => layoutRoute,
    path: "/",
    component: () => <div>sandboxes page</div>,
  }) as unknown as AnyRoute;
  const router = createRouter({
    routeTree: rootRoute.addChildren([layoutRoute.addChildren([indexRoute])]),
    history: createMemoryHistory({
      initialEntries: [`/sandbox-groups/${id}`],
    }),
    context: {
      client: client.client as never,
      session: {} as never,
      workspaceId: A,
    },
  });
  render(<RouterProvider router={router} />, { wrapper: Workspaces });
  await router.load();
  return { router, switched, sent: client.sent };
}

describe("a link to a sandbox group of another workspace (w1/227)", () => {
  it("reads the group by id alone, selects its workspace and opens it", async () => {
    const { router, switched, sent } = await openGroup(IN_B);

    expect(
      await screen.findByRole("heading", { level: 1, name: "agents" }),
    ).toBeInTheDocument();
    expect(screen.getByText("sandboxes page")).toBeInTheDocument();
    expect(switched).toEqual([B]);
    expect(screen.queryByText(/Sandbox group (deleted|not found)/)).toBeNull();
    // The loader and the page both read it without naming a workspace.
    const reads = sent.filter((op) => op.name === "SandboxGroup");
    expect(reads.length).toBeGreaterThan(0);
    for (const read of reads) expect(read.variables).toEqual({ id: IN_B });
    expect(router.state.location.pathname).toBe(`/sandbox-groups/${IN_B}`);
  });

  it.each([
    [
      "not found",
      () => refusal("SANDBOX_GROUP_NOT_FOUND"),
      "Sandbox group not found",
    ],
    ["refused", () => refusal("FORBIDDEN"), "Access denied"],
  ])(
    "draws a group of a workspace the user is not in as %s, selection unchanged",
    async (_answer, foreign, heading) => {
      const { router, switched } = await openGroup(IN_FOREIGN, bexApi(foreign));

      expect(
        await screen.findByRole("heading", { name: heading }),
      ).toBeInTheDocument();
      expect(screen.queryByText("theirs")).toBeNull();
      expect(screen.queryByText("sandboxes page")).toBeNull();
      expect(switched).toEqual([]);
      expect(router.state.location.pathname).toBe(
        `/sandbox-groups/${IN_FOREIGN}`,
      );
    },
  );
});
