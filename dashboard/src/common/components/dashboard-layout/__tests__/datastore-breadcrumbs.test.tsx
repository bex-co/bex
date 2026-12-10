import { render, screen } from "@testing-library/react";
import {
  Outlet,
  RouterProvider,
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
} from "@tanstack/react-router";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { DashboardBreadcrumbs } from "../dashboard-breadcrumbs";

// w4/144: a Postgres or Key Value page showed only "Key Value red-…" even when
// the store sat in a project and environment.
type Detail = {
  id: string;
  name: string;
  projectId?: string | null;
  environmentId?: string | null;
};

const state = vi.hoisted(() => ({
  database: null as Detail | null,
  keyValue: null as Detail | null,
  loading: false,
  // What the workspace's Projects and Environments lists say each holds.
  listedDatabaseIds: [] as string[],
  listedKeyValueIds: [] as string[],
}));

vi.mock("@/features/databases/hooks/use-database", () => ({
  useDatabase: () => ({ database: state.database, loading: state.loading }),
}));
vi.mock("@/features/keyvalue/hooks/use-key-value", () => ({
  useKeyValue: () => ({ keyValue: state.keyValue, loading: state.loading }),
}));

vi.mock("@/features/projects/hooks/use-projects", () => ({
  useProjects: () => ({
    projects: [
      {
        id: "prj-storefront",
        name: "Storefront",
        ownerId: "tea-one",
        serviceIds: [],
        databaseIds: state.listedDatabaseIds,
        keyValueIds: state.listedKeyValueIds,
      },
    ],
    loading: false,
    error: undefined,
    refetch: vi.fn(),
  }),
}));

vi.mock("@/features/environments/hooks/use-environments", () => ({
  useEnvironments: (projectId: string | null) => ({
    environments: projectId
      ? [
          {
            id: "env-staging",
            projectId: "prj-storefront",
            name: "Staging",
            serviceIds: [],
            databaseIds: state.listedDatabaseIds,
            keyValueIds: state.listedKeyValueIds,
          },
        ]
      : [],
    loading: false,
    error: undefined,
    refetch: vi.fn(),
  }),
}));

beforeEach(() => {
  state.database = {
    id: "dpg-main",
    name: "primary-db",
    projectId: "prj-storefront",
    environmentId: "env-staging",
  };
  state.keyValue = {
    id: "red-cache",
    name: "session-cache",
    projectId: null,
    environmentId: null,
  };
  state.loading = false;
  state.listedDatabaseIds = ["dpg-main"];
  state.listedKeyValueIds = [];
});

function renderAt(pathname: string) {
  const root = createRootRoute({ component: () => <Outlet /> });
  const routes = [
    "/databases/$databaseId",
    "/databases/$databaseId/$page",
    "/keyvalue/$keyValueId",
    "/keyvalue/$keyValueId/$page",
  ].map((path) =>
    createRoute({
      getParentRoute: () => root,
      path,
      component: DashboardBreadcrumbs,
    }),
  );
  const router = createRouter({
    routeTree: root.addChildren(routes),
    history: createMemoryHistory({ initialEntries: [pathname] }),
    context: {} as never,
  });
  render(<RouterProvider router={router} />);
}

describe("datastore breadcrumbs (w4/144)", () => {
  it("places a grouped Postgres under its project and environment, by name", async () => {
    renderAt("/databases/dpg-main");

    const nav = await screen.findByRole("navigation", { name: "Breadcrumbs" });
    expect(
      screen.getByRole("button", { name: /Storefront/ }),
    ).toBeInTheDocument();
    expect(screen.getByRole("button", { name: /Staging/ })).toBeInTheDocument();
    expect(nav).toHaveTextContent("primary-db");
    expect(nav).not.toHaveTextContent("dpg-main");
  });

  // Logs and Metrics draw no database header (w3/117): the trail still
  // names the database there.
  it.each(["logs", "metrics"])(
    "names the Postgres on its %s page, which has no header",
    async (page) => {
      renderAt(`/databases/dpg-main/${page}`);

      const nav = await screen.findByRole("navigation", {
        name: "Breadcrumbs",
      });
      expect(nav).toHaveTextContent("primary-db");
      expect(
        screen.getByRole("button", { name: /Staging/ }),
      ).toBeInTheDocument();
    },
  );

  it("keeps an ungrouped Key Value's type crumb, with its name as the leaf", async () => {
    renderAt("/keyvalue/red-cache");

    const nav = await screen.findByRole("navigation", { name: "Breadcrumbs" });
    expect(nav).toHaveTextContent("Key Value");
    expect(nav).toHaveTextContent("session-cache");
    expect(nav).not.toHaveTextContent("red-cache");
    expect(screen.queryByRole("button", { name: /Storefront/ })).toBeNull();
  });

  // Logs and Metrics draw no Key Value header (w3/128): the trail still
  // names the instance there.
  it.each(["logs", "metrics"])(
    "names the Key Value on its %s page, which has no header",
    async (page) => {
      renderAt(`/keyvalue/red-cache/${page}`);

      const nav = await screen.findByRole("navigation", {
        name: "Breadcrumbs",
      });
      expect(nav).toHaveTextContent("Key Value");
      expect(nav).toHaveTextContent("session-cache");
      expect(nav).not.toHaveTextContent("red-cache");
    },
  );
});

// w3-routine/234: right after a create into an environment, the Projects list
// cached before the create does not hold the new store's id. The store's own
// read does, and the trail follows it.
describe("datastore placement from the store's own read (w3-routine/234)", () => {
  it("places a new Postgres the cached lists do not hold yet", async () => {
    state.listedDatabaseIds = [];
    renderAt("/databases/dpg-main");

    const nav = await screen.findByRole("navigation", { name: "Breadcrumbs" });
    expect(
      screen.getByRole("button", { name: /Storefront/ }),
    ).toBeInTheDocument();
    expect(screen.getByRole("button", { name: /Staging/ })).toBeInTheDocument();
    expect(nav).toHaveTextContent("primary-db");
    expect(nav).not.toHaveTextContent("Database");
  });

  it("places a new Key Value the cached lists do not hold yet", async () => {
    state.keyValue = {
      id: "red-cache",
      name: "session-cache",
      projectId: "prj-storefront",
      environmentId: "env-staging",
    };
    renderAt("/keyvalue/red-cache");

    const nav = await screen.findByRole("navigation", { name: "Breadcrumbs" });
    expect(
      screen.getByRole("button", { name: /Storefront/ }),
    ).toBeInTheDocument();
    expect(screen.getByRole("button", { name: /Staging/ })).toBeInTheDocument();
    expect(nav).toHaveTextContent("session-cache");
    expect(nav).not.toHaveTextContent("Key Value");
  });

  it("keeps the type crumb for a store its read puts in no project, whatever the lists say", async () => {
    state.database = {
      id: "dpg-main",
      name: "primary-db",
      projectId: null,
      environmentId: null,
    };
    renderAt("/databases/dpg-main");

    const nav = await screen.findByRole("navigation", { name: "Breadcrumbs" });
    expect(nav).toHaveTextContent("Database");
    expect(nav).toHaveTextContent("primary-db");
    expect(screen.queryByRole("button", { name: /Storefront/ })).toBeNull();
  });

  it("draws a placeholder, not the type crumb, while the store's read is pending", async () => {
    state.keyValue = null;
    state.loading = true;
    renderAt("/keyvalue/red-cache");

    const nav = await screen.findByRole("navigation", { name: "Breadcrumbs" });
    expect(nav).not.toHaveTextContent("Key Value");
    expect(nav.querySelector('[data-slot="skeleton"]')).not.toBeNull();
    expect(screen.queryByRole("button", { name: /Storefront/ })).toBeNull();
  });
});
