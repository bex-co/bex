import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { ApolloProvider } from "@apollo/client/react";
import {
  Outlet,
  RouterProvider,
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
} from "@tanstack/react-router";
import { beforeAll, describe, expect, it, vi } from "vitest";
import {
  BlueprintDocument,
  DatabaseDocument,
  ServerDocument,
} from "@/graphql/definitions";
import { fakeBexApi, settle, type Answers } from "@/test/fake-bex-api";
import { DashboardBreadcrumbs } from "../dashboard-breadcrumbs";

// w36/m1149: a resource page's breadcrumb reads only what its closed trail
// draws. The resource switcher reads the workspace's lists as it opens, the
// Blueprint one once its crumb is hovered, focused or opened; a resource in no
// project reads no projects; a resource in one reads its project and environment at once, so
// their names never wait on a hover. Real hooks over a real Apollo client and
// a fake bex-api that records every read.

vi.mock("@/features/workspaces/context/hooks", async () =>
  (await import("@/test/mocks/workspace")).mockWorkspaceContext("tea-1"),
);

/** What the resource switcher reads, wherever the resource is. */
const SWITCHER_LISTS = [
  "Databases",
  "EnvGroupScopeIndex",
  "KeyValues",
  "Services",
];

beforeAll(() => {
  if (!Element.prototype.hasPointerCapture) {
    Element.prototype.hasPointerCapture = () => false;
  }
});

const placed = (grouped: boolean) =>
  grouped
    ? { projectId: "prj-1", environmentId: "evm-1" }
    : { projectId: null, environmentId: null };

function answers(grouped: boolean): Record<string, Answers> {
  return {
    Server: {
      server: {
        __typename: "Service",
        id: "srv-1",
        name: "api",
        ownerId: "tea-1",
        ...placed(grouped),
      },
    },
    Database: {
      database: {
        __typename: "Database",
        id: "dpg-1",
        name: "orders",
        ownerId: "tea-1",
        ...placed(grouped),
      },
    },
    Blueprint: {
      blueprint: { __typename: "Blueprint", id: "exs-1", name: "platform" },
    },
    Services: {
      services: [
        { __typename: "Service", id: "srv-1", name: "api" },
        { __typename: "Service", id: "srv-2", name: "worker" },
      ],
    },
    Databases: { databases: [] },
    KeyValues: { keyValues: [] },
    SandboxGroups: { sandboxGroups: [] },
    EnvGroupScopeIndex: { projects: [], workspaceEnvironments: [] },
    Blueprints: {
      blueprints: [
        { __typename: "Blueprint", id: "exs-1", name: "platform" },
        { __typename: "Blueprint", id: "exs-2", name: "docs" },
      ],
    },
    Projects: {
      projects: [
        {
          __typename: "Project",
          id: "prj-1",
          name: "Core",
          serviceIds: ["srv-1"],
          databaseIds: ["dpg-1"],
        },
      ],
    },
    Environments: {
      environments: [
        {
          __typename: "Environment",
          id: "evm-1",
          name: "Production",
          projectId: "prj-1",
        },
      ],
    },
  };
}

/** The page's own loader read the resource; then the trail mounts. */
async function renderAt(pathname: string, grouped = false) {
  const api = fakeBexApi(answers(grouped));
  await Promise.all([
    api.client.query({ query: ServerDocument, variables: { id: "srv-1" } }),
    api.client.query({ query: DatabaseDocument, variables: { id: "dpg-1" } }),
    api.client.query({ query: BlueprintDocument, variables: { id: "exs-1" } }),
  ]);
  const from = api.asked.length;
  const root = createRootRoute({
    component: () => (
      <>
        <DashboardBreadcrumbs />
        <Outlet />
      </>
    ),
  });
  const routes = [
    "/services/$serviceId",
    "/databases/$databaseId",
    "/blueprints/$blueprintId",
  ].map((path) =>
    createRoute({ getParentRoute: () => root, path, component: () => null }),
  );
  const router = createRouter({
    routeTree: root.addChildren(routes),
    history: createMemoryHistory({ initialEntries: [pathname] }),
    context: {} as never,
  });
  render(
    <ApolloProvider client={api.client}>
      <RouterProvider router={router} />
    </ApolloProvider>,
  );
  await screen.findByRole("navigation", { name: "Breadcrumbs" });
  await settle();
  return { asked: () => api.names().slice(from) };
}

describe("a resource's breadcrumb reads only what its closed trail draws (w36/m1149)", () => {
  it.each([
    ["/services/srv-1", "api", false, ["SandboxGroups", ...SWITCHER_LISTS]],
    ["/databases/dpg-1", "orders", false, ["SandboxGroups", ...SWITCHER_LISTS]],
    ["/services/srv-1", "api", true, SWITCHER_LISTS],
  ])(
    "reads the switcher's lists of %s (%s, grouped: %s) once each, as its menu opens",
    async (pathname, name, grouped, lists) => {
      const user = userEvent.setup();
      const { asked } = await renderAt(pathname, grouped);
      const loaded = asked().length;

      await user.hover(screen.getByText(name));
      await settle();
      expect(asked()).toHaveLength(loaded);

      await user.click(screen.getByRole("button", { name: "Switch service" }));
      await screen.findByRole("menuitem", { name });
      await settle();
      expect(asked().slice(loaded).sort()).toEqual([...lists].sort());
    },
  );

  it("reads a Blueprint's switcher list once its crumb is hovered", async () => {
    const user = userEvent.setup();
    const { asked } = await renderAt("/blueprints/exs-1");
    const name = await screen.findByText("platform");
    expect(asked()).toEqual([]);

    await user.hover(name);
    await waitFor(() => expect(asked()).toEqual(["Blueprints"]));
    await user.click(screen.getByRole("button", { name: "Switch Blueprint" }));
    expect(
      (await screen.findAllByRole("menuitem")).map((item) => item.textContent),
    ).toEqual(["platform", "docs"]);
  });

  it.each(["/services/srv-1", "/databases/dpg-1"])(
    "reads no projects for %s in no project",
    async (pathname) => {
      const { asked } = await renderAt(pathname);
      expect(asked()).toEqual([]);
    },
  );

  it.each([
    ["/services/srv-1", "api"],
    ["/databases/dpg-1", "orders"],
  ])(
    "names %s's project and environment at once, with no hover",
    async (pathname, name) => {
      const { asked } = await renderAt(pathname, true);
      const nav = screen.getByRole("navigation", { name: "Breadcrumbs" });
      await waitFor(() => expect(nav).toHaveTextContent("Core"));
      expect(nav).toHaveTextContent("Production");
      expect(nav).toHaveTextContent(name);
      expect(asked().sort()).toEqual(["Environments", "Projects"]);
    },
  );
});
