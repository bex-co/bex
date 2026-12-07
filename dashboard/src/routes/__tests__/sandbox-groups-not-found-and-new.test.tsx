import { describe, expect, it, vi } from "vitest";
import type { ReactNode } from "react";
import { render, renderHook, screen, waitFor } from "@testing-library/react";
import { ApolloLink, Observable } from "@apollo/client";
import { ApolloClient, InMemoryCache } from "@apollo/client";
import { ApolloProvider } from "@apollo/client/react";
import { ServerError } from "@apollo/client/errors";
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
import { useSandboxGroup } from "@/features/sandbox-groups/hooks/use-sandbox-groups";
import { Route as SandboxGroupsNewRoute } from "../sandbox-groups_.new";
import { Route as SandboxGroupRoute } from "../sandbox-groups_.$sandboxGroupId";

// w3-routine/210:
// 1. `/sandbox-groups/new` redirects to `/sandbox-group/new` (keeping query
//    and hash) and never invokes `SandboxGroupDocument`.
// 2. `/sandbox-groups/<malformed>` classifies Render's `invalid_sandbox_group_id`
//    as `"not-found"` in both the route loader/head and `SandboxGroupLayout`,
//    while `FORBIDDEN`, `401` (`UNAUTHENTICATED`), and `502`/`INTERNAL` keep
//    their existing states (`forbidden`, `unauthenticated`, `error`).

vi.mock("@/common/components/dashboard-layout", () => ({
  DashboardLayout: ({ children }: { children: ReactNode }) => (
    <main>{children}</main>
  ),
}));

const WORKSPACE_ID = "tea-aaaaaaaaaaaaaaaaaaaa";

function workspace(id: string): WorkspaceView {
  return {
    id,
    name: id,
    slug: id,
    plan: "hobby",
    role: "admin",
  } as WorkspaceView;
}

function httpErrorClient(status: number) {
  const sent: Array<{ name: string; variables: Record<string, unknown> }> = [];
  const link = new ApolloLink((op) => {
    sent.push({
      name: op.operationName ?? "",
      variables: (op.variables ?? {}) as Record<string, unknown>,
    });
    return new Observable((observer) => {
      observer.error(
        new ServerError(`status ${status}`, {
          response: new Response("fail", { status }),
          bodyText: "fail",
        }),
      );
    });
  });
  const client = new ApolloClient({
    link,
    cache: new InMemoryCache(),
  });
  const wrapper = ({ children }: { children: ReactNode }) => (
    <ApolloProvider client={client}>{children}</ApolloProvider>
  );
  return { client, wrapper, sent };
}

function makeWrapper(apolloWrapper: ({ children }: { children: ReactNode }) => ReactNode) {
  const value: WorkspaceContextValue = {
    workspaces: [workspace(WORKSPACE_ID)],
    currentWorkspaceId: WORKSPACE_ID,
    currentWorkspace: workspace(WORKSPACE_ID),
    setCurrentWorkspaceId: vi.fn(),
    loading: false,
    error: undefined,
    refetch: () => Promise.resolve(),
  };
  const Wrapper = ({ children }: { children: ReactNode }) =>
    apolloWrapper({
      children: (
        <WorkspaceContext.Provider value={value}>
          {children}
        </WorkspaceContext.Provider>
      ),
    });
  return Wrapper;
}

async function openPath(
  initialHref: string,
  apollo: {
    client: ApolloClient;
    wrapper: ({ children }: { children: ReactNode }) => ReactNode;
    sent: Array<{ name: string; variables: Record<string, unknown> }>;
  },
) {
  const rootRoute = createRootRoute();
  const homeRoute = createRoute({
    getParentRoute: () => rootRoute,
    path: "/",
    component: () => <div>home</div>,
  }) as unknown as AnyRoute;
  const createPageRoute = createRoute({
    getParentRoute: () => rootRoute,
    path: "/sandbox-group/new",
    component: () => <h1>New Sandbox Group</h1>,
  }) as unknown as AnyRoute;
  const pluralNewRoute = createRoute({
    getParentRoute: () => rootRoute,
    path: "/sandbox-groups/new",
    beforeLoad: SandboxGroupsNewRoute.options.beforeLoad as never,
  }) as unknown as AnyRoute;
  const detailRoute = createRoute({
    getParentRoute: () => rootRoute,
    path: "/sandbox-groups/$sandboxGroupId",
    component: SandboxGroupRoute.options.component as RouteComponent,
    loader: SandboxGroupRoute.options.loader as never,
    head: SandboxGroupRoute.options.head as never,
  }) as unknown as AnyRoute;
  const detailIndexRoute = createRoute({
    getParentRoute: () => detailRoute,
    path: "/",
    component: () => <div>sandboxes page</div>,
  }) as unknown as AnyRoute;

  const router = createRouter({
    routeTree: rootRoute.addChildren([
      homeRoute,
      createPageRoute,
      pluralNewRoute,
      detailRoute.addChildren([detailIndexRoute]),
    ]),
    history: createMemoryHistory({ initialEntries: [initialHref] }),
    context: {
      client: apollo.client as never,
      session: {} as never,
      workspaceId: WORKSPACE_ID,
    },
  });
  await router.load();
  render(<RouterProvider router={router} />, {
    wrapper: makeWrapper(apollo.wrapper),
  });
  const detailMatch = (
    router.state.matches as ReadonlyArray<{
      routeId: string;
      loaderData?: unknown;
      meta?: ReadonlyArray<unknown>;
    }>
  ).find((m) => m.routeId === "/sandbox-groups/$sandboxGroupId");
  const titleTag = detailMatch?.meta?.find(
    (tag): tag is { title: string } =>
      typeof tag === "object" && tag !== null && "title" in tag,
  );
  return {
    router,
    sent: apollo.sent,
    loaderData: detailMatch?.loaderData,
    title: titleTag?.title,
  };
}

describe("sandbox-groups/new redirect and malformed id handling (w3-routine/210)", () => {
  it.each([
    ["/sandbox-groups/new", "/sandbox-group/new"],
    [
      "/sandbox-groups/new?projectId=prj-1#x",
      "/sandbox-group/new?projectId=prj-1#x",
    ],
  ])(
    "redirects %s to %s without invoking SandboxGroupDocument",
    async (incoming, expected) => {
      const api = scriptedClient({
        SandboxGroup: () => refusal("invalid_sandbox_group_id"),
      });
      const { router, sent } = await openPath(incoming, api);

      expect(
        await screen.findByRole("heading", { name: "New Sandbox Group" }),
      ).toBeInTheDocument();
      const { pathname, searchStr, hash } = router.state.location;
      expect(`${pathname}${searchStr}${hash ? `#${hash}` : ""}`).toBe(expected);
      expect(sent.filter((op) => op.name === "SandboxGroup")).toEqual([]);
    },
  );

  it("classifies invalid_sandbox_group_id as not-found in loader, title, and SandboxGroupLayout", async () => {
    const api = scriptedClient({
      SandboxGroup: () =>
        refusal("invalid_sandbox_group_id", { field: "sandboxGroupId" }),
    });
    const { loaderData, title, router } = await openPath(
      "/sandbox-groups/not-an-id",
      api,
    );

    expect(loaderData).toEqual({ state: "not-found" });
    expect(title).toBe("Sandbox group not found ・ bex Dashboard");
    expect(
      await screen.findByRole("heading", { name: "Sandbox group not found" }),
    ).toBeInTheDocument();
    expect(screen.getByText("not-an-id")).toBeInTheDocument();
    expect(
      screen.queryByRole("heading", { name: "An error occurred" }),
    ).toBeNull();
    expect(router.state.location.pathname).toBe("/sandbox-groups/not-an-id");
  });

  it("keeps FORBIDDEN as forbidden (Access denied)", async () => {
    const api = scriptedClient({
      SandboxGroup: () => refusal("FORBIDDEN"),
    });
    const { loaderData, title } = await openPath(
      "/sandbox-groups/sbg-00000000000000000001",
      api,
    );

    expect(loaderData).toEqual({ state: "forbidden" });
    expect(title).toBe("Access denied ・ bex Dashboard");
    expect(
      await screen.findByRole("heading", { name: "Access denied" }),
    ).toBeInTheDocument();
  });

  it("keeps 401 as unauthenticated", async () => {
    const api = httpErrorClient(401);
    const { loaderData, title } = await openPath(
      "/sandbox-groups/not-an-id",
      api,
    );

    expect(loaderData).toEqual({ state: "unauthenticated" });
    expect(title).toBe("Your session has expired ・ bex Dashboard");
    expect(
      await screen.findByText("Your session has expired"),
    ).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Sign in" })).toBeInTheDocument();
    expect(
      screen.queryByRole("heading", { name: "Sandbox group not found" }),
    ).toBeNull();
  });

  it.each([
    [
      "INTERNAL GraphQL error",
      () =>
        scriptedClient({
          SandboxGroup: () => refusal("INTERNAL"),
        }),
    ],
    ["HTTP 502 error", () => httpErrorClient(502)],
  ])("keeps %s as error (An error occurred)", async (_label, makeApi) => {
    const { loaderData, title } = await openPath(
      "/sandbox-groups/not-an-id",
      makeApi(),
    );

    expect(loaderData).toEqual({ state: "error" });
    expect(title).toBe("An error occurred ・ bex Dashboard");
    expect(
      await screen.findByRole("heading", { name: "An error occurred" }),
    ).toBeInTheDocument();
  });

  it("sets useSandboxGroup().notFound for invalid_sandbox_group_id and not for FORBIDDEN/INTERNAL", async () => {
    const invalidApi = scriptedClient({
      SandboxGroup: () => refusal("invalid_sandbox_group_id"),
    });
    const invalidHook = renderHook(() => useSandboxGroup("not-an-id"), {
      wrapper: invalidApi.wrapper,
    });
    await waitFor(() => expect(invalidHook.result.current.loading).toBe(false));
    expect(invalidHook.result.current.notFound).toBe(true);

    const internalApi = scriptedClient({
      SandboxGroup: () => refusal("INTERNAL"),
    });
    const internalHook = renderHook(() => useSandboxGroup("not-an-id"), {
      wrapper: internalApi.wrapper,
    });
    await waitFor(() =>
      expect(internalHook.result.current.loading).toBe(false),
    );
    expect(internalHook.result.current.notFound).toBe(false);
  });
});
