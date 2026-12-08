import { describe, expect, it, vi } from "vitest";
import type { ReactNode } from "react";
import { render, screen } from "@testing-library/react";
import type { ApolloClient } from "@apollo/client";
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
import { Route as DatabasesNewRoute } from "../databases.new";
import { Route as DatabaseRoute } from "../databases.$databaseId";
import { Route as WebhookNewRoute } from "../webhook.new";
import { Route as WebhookRoute } from "../webhook.$webhookId";
import { Route as ProjectNewRoute } from "../project.new";
import { Route as ProjectRoute } from "../project.$projectId";

// w3-routine/215:
// 1. `/databases/new`, `/webhook/new`, and `/project/new` redirect in
//    `beforeLoad` to `/new/database`, `/webhooks/new`, and `/?new=project`
//    (preserving query string and hash) without invoking `DatabaseDocument`,
//    `WebhookEndpointDocument`, or `ProjectDocument`.
// 2. Malformed IDs (`/databases/not-a-valid-id`, `/webhook/not-a-valid-id`,
//    `/project/not-a-valid-id`) still match their `$id` detail routes and
//    render "Page not found".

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

function makeWrapper(
  apolloWrapper: ({ children }: { children: ReactNode }) => ReactNode,
) {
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
    component: () => <h1>Overview</h1>,
  }) as unknown as AnyRoute;
  const newDatabaseRoute = createRoute({
    getParentRoute: () => rootRoute,
    path: "/new/database",
    component: () => <h1>New Postgres</h1>,
  }) as unknown as AnyRoute;
  const newWebhookRoute = createRoute({
    getParentRoute: () => rootRoute,
    path: "/webhooks/new",
    component: () => <h1>Create a new webhook</h1>,
  }) as unknown as AnyRoute;
  const webhooksListRoute = createRoute({
    getParentRoute: () => rootRoute,
    path: "/webhooks",
    component: () => <h1>Webhooks</h1>,
  }) as unknown as AnyRoute;

  const databasesNewRoute = createRoute({
    getParentRoute: () => rootRoute,
    path: "/databases/new",
    beforeLoad: DatabasesNewRoute.options.beforeLoad as never,
  }) as unknown as AnyRoute;
  const databaseDetailRoute = createRoute({
    getParentRoute: () => rootRoute,
    path: "/databases/$databaseId",
    component: DatabaseRoute.options.component as RouteComponent,
    loader: DatabaseRoute.options.loader as never,
    head: DatabaseRoute.options.head as never,
  }) as unknown as AnyRoute;
  const databaseIndexRoute = createRoute({
    getParentRoute: () => databaseDetailRoute,
    path: "/",
    component: () => <div>database info</div>,
  }) as unknown as AnyRoute;

  const webhookNewRoute = createRoute({
    getParentRoute: () => rootRoute,
    path: "/webhook/new",
    beforeLoad: WebhookNewRoute.options.beforeLoad as never,
  }) as unknown as AnyRoute;
  const webhookDetailRoute = createRoute({
    getParentRoute: () => rootRoute,
    path: "/webhook/$webhookId",
    component: WebhookRoute.options.component as RouteComponent,
    loader: WebhookRoute.options.loader as never,
    head: WebhookRoute.options.head as never,
  }) as unknown as AnyRoute;
  const webhookIndexRoute = createRoute({
    getParentRoute: () => webhookDetailRoute,
    path: "/",
    component: () => <div>webhook activity</div>,
  }) as unknown as AnyRoute;

  const projectNewRoute = createRoute({
    getParentRoute: () => rootRoute,
    path: "/project/new",
    beforeLoad: ProjectNewRoute.options.beforeLoad as never,
  }) as unknown as AnyRoute;
  const projectDetailRoute = createRoute({
    getParentRoute: () => rootRoute,
    path: "/project/$projectId",
    component: ProjectRoute.options.component as RouteComponent,
    loader: ProjectRoute.options.loader as never,
    head: ProjectRoute.options.head as never,
  }) as unknown as AnyRoute;
  const projectIndexRoute = createRoute({
    getParentRoute: () => projectDetailRoute,
    path: "/",
    component: () => <div>project overview</div>,
  }) as unknown as AnyRoute;

  const router = createRouter({
    routeTree: rootRoute.addChildren([
      homeRoute,
      newDatabaseRoute,
      newWebhookRoute,
      webhooksListRoute,
      databasesNewRoute,
      databaseDetailRoute.addChildren([databaseIndexRoute]),
      webhookNewRoute,
      webhookDetailRoute.addChildren([webhookIndexRoute]),
      projectNewRoute,
      projectDetailRoute.addChildren([projectIndexRoute]),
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
  const { pathname, searchStr, hash } = router.state.location;
  return {
    router,
    sent: apollo.sent,
    href: `${pathname}${searchStr}${hash ? `#${hash}` : ""}`,
  };
}

describe("detail /<segment>/new create redirects (w3-routine/215)", () => {
  it.each([
    ["/databases/new", "/new/database", "New Postgres", "Database"],
    [
      "/databases/new?projectId=prj-1#x",
      "/new/database?projectId=prj-1#x",
      "New Postgres",
      "Database",
    ],
    ["/webhook/new", "/webhooks/new", "Create a new webhook", "WebhookEndpoint"],
    [
      "/webhook/new?x=1#h",
      "/webhooks/new?x=1#h",
      "Create a new webhook",
      "WebhookEndpoint",
    ],
    ["/project/new", "/?new=project", "Overview", "Project"],
    ["/project/new?x=1#h", "/?new=project&x=1#h", "Overview", "Project"],
    [
      "/project/new?new=ignored&x=1#h",
      "/?new=project&x=1#h",
      "Overview",
      "Project",
    ],
  ])(
    "redirects %s to %s without invoking %s",
    async (incoming, expectedHref, heading, forbiddenOp) => {
      const api = scriptedClient({});
      const { href, sent } = await openPath(incoming, api);

      expect(
        await screen.findByRole("heading", { name: heading }),
      ).toBeInTheDocument();
      expect(href).toBe(expectedHref);
      expect(sent.filter((op) => op.name === forbiddenOp)).toEqual([]);
    },
  );

  it.each([
    ["/databases/not-a-valid-id", "Database"],
    ["/webhook/not-a-valid-id", "WebhookEndpoint"],
    ["/project/not-a-valid-id", "Project"],
  ])(
    "keeps malformed %s on its detail route and renders Page not found",
    async (path, opName) => {
      const api = scriptedClient({
        [opName]: () => refusal("NOT_FOUND"),
      });
      const { href, sent } = await openPath(path, api);

      expect(
        await screen.findByRole("heading", { name: "Page not found" }),
      ).toBeInTheDocument();
      expect(screen.getByText("not-a-valid-id")).toBeInTheDocument();
      expect(href).toBe(path);
      expect(sent.some((op) => op.name === opName)).toBe(true);
    },
  );
});
