import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { ApolloClient, ApolloLink, InMemoryCache } from "@apollo/client";
import { ApolloProvider } from "@apollo/client/react";
import { Observable } from "rxjs";
import {
  Outlet,
  RouterProvider,
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
} from "@tanstack/react-router";
import { beforeAll, beforeEach, describe, expect, it, vi } from "vitest";
import { ProjectDocument } from "@/graphql/definitions";
import { DashboardBreadcrumbs } from "../dashboard-breadcrumbs";

// w1/m683: an environment's settings page reads Project › Environment, as
// Render's trail does; the project page at an environment's URL keeps the
// project alone, as Render's does.
const STOREFRONT = {
  id: "prj-shop",
  name: "storefront",
  ownerId: "tea-1",
  environmentIds: ["evm-staging"],
  serviceIds: [],
  databaseIds: [],
  keyValueIds: [],
};

const lists = vi.hoisted(() => ({
  // null: the read is still in flight.
  projects: null as unknown[] | null,
  environments: null as unknown[] | null,
}));

vi.mock("@/features/projects/hooks/use-projects", async (importOriginal) => ({
  ...(await importOriginal<
    typeof import("@/features/projects/hooks/use-projects")
  >()),
  useProjects: () => ({
    projects: lists.projects ?? [],
    loading: lists.projects === null,
  }),
}));

const environmentsFor = vi.hoisted(() => vi.fn());
vi.mock("@/features/environments/hooks/use-environments", () => ({
  useEnvironments: (projectId: string | null) => {
    environmentsFor(projectId);
    return {
      environments: projectId ? (lists.environments ?? []) : [],
      loading: lists.environments === null,
    };
  },
}));

beforeAll(() => {
  if (!Element.prototype.hasPointerCapture) {
    Element.prototype.hasPointerCapture = () => false;
  }
});

beforeEach(() => {
  lists.projects = [STOREFRONT];
  lists.environments = [
    { id: "evm-staging", projectId: "prj-shop", name: "Staging" },
  ];
});

/** Apollo as the page's loaders leave it: `projectRead` writes the project
 *  route loader's `Project` read into the cache. Every request the trail
 *  makes is recorded, and none is ever answered. */
function apolloClient({ projectRead }: { projectRead: boolean }) {
  const sent: string[] = [];
  const client = new ApolloClient({
    cache: new InMemoryCache(),
    link: new ApolloLink((operation) => {
      sent.push(operation.operationName ?? "");
      return new Observable(() => {});
    }),
  });
  if (projectRead) {
    client.cache.writeQuery({
      query: ProjectDocument,
      variables: { id: "prj-shop" },
      data: { project: { __typename: "Project", ...STOREFRONT } },
    });
  }
  return { client, sent };
}

function renderAt(pathname: string, { projectRead = false } = {}) {
  const root = createRootRoute({ component: () => <Outlet /> });
  const routes = [
    "/project/$projectId/environment/$environmentId",
    "/project/$projectId/environment/$environmentId/settings",
    "/project/$projectId/environment/$environmentId/new",
    "/project/$projectId/environment/$environmentId/new/env-group",
    "/project/$projectId/environment/$environmentId/$serviceTypeSlug/new",
    "/new/env-group",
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
  const { client, sent } = apolloClient({ projectRead });
  render(
    <ApolloProvider client={client}>
      <RouterProvider router={router} />
    </ApolloProvider>,
  );
  return Object.assign(router, { sent });
}

describe("project breadcrumbs", () => {
  it("adds the environment on its settings page", async () => {
    renderAt("/project/prj-shop/environment/evm-staging/settings");

    expect(
      await screen.findByRole("button", { name: /storefront/ }),
    ).toBeInTheDocument();
    expect(screen.getByRole("button", { name: /Staging/ })).toBeInTheDocument();
  });

  it("keeps the project alone at the environment's URL", async () => {
    renderAt("/project/prj-shop/environment/evm-staging");

    expect(
      await screen.findByRole("button", { name: /storefront/ }),
    ).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: /Staging/ })).toBeNull();
    // Nor does it read the environments it would not show.
    expect(environmentsFor).toHaveBeenLastCalledWith(null);
  });

  // Render's create pages inside an environment start their trail at the
  // project and environment (w1/m684).
  it("reads Project › Environment on the environment's chooser", async () => {
    renderAt("/project/prj-shop/environment/evm-staging/new");

    expect(
      await screen.findByRole("button", { name: /storefront/ }),
    ).toBeInTheDocument();
    expect(screen.getByRole("button", { name: /Staging/ })).toBeInTheDocument();
    expect(screen.queryByText("New Environment Group")).toBeNull();
  });

  it("names New Environment Group after its environment, and under Environment Groups outside one", async () => {
    renderAt("/project/prj-shop/environment/evm-staging/new/env-group");
    expect(
      await screen.findByRole("button", { name: /Staging/ }),
    ).toBeInTheDocument();
    expect(screen.getByText("New Environment Group")).toBeInTheDocument();
  });

  it("puts the workspace's New Environment Group under Environment Groups", async () => {
    renderAt("/new/env-group");
    expect(
      await screen.findByRole("link", { name: "Environment Groups" }),
    ).toHaveAttribute("href", "/env-groups");
    expect(screen.getByText("New Environment Group")).toBeInTheDocument();
  });

  // w1/188: on a direct load the project route's loader has read the project
  // before the page paints, and the workspace's `Projects` list follows only
  // in the browser. The trail names the project from that read, and never
  // shows the raw id the URL carries.
  it("names the project from its own read while the Projects list is pending", async () => {
    lists.projects = null;
    lists.environments = null;
    const { sent } = renderAt(
      "/project/prj-shop/environment/evm-staging/settings",
      { projectRead: true },
    );

    const trail = await screen.findByRole("navigation", {
      name: "Breadcrumbs",
    });
    expect(
      within(trail).getByRole("button", { name: "storefront" }),
    ).toBeInTheDocument();
    // The environment's crumb waits on a bar of a fixed size.
    const environment = within(trail).getByRole("button", {
      name: "Switch environment",
    });
    expect(environment.querySelector('[data-slot="skeleton"]')).not.toBeNull();
    expect(trail).not.toHaveTextContent(/prj-shop|evm-staging/);
    // The crumb made no read of its own; the page's crumb reads the views its
    // menu lists, as the sidebar does.
    expect(sent.filter((name) => name !== "SavedSearches")).toEqual([]);
  });

  it("draws a fixed-size bar, not the id, while no read names the project", async () => {
    lists.projects = null;
    const { sent } = renderAt("/project/prj-shop/environment/evm-staging/new");

    const trail = await screen.findByRole("navigation", {
      name: "Breadcrumbs",
    });
    const project = within(trail).getByRole("button", {
      name: "Switch project",
    });
    expect(
      project.querySelector('[data-slot="skeleton"]')?.parentElement,
    ).toHaveClass("h-4", "w-24");
    expect(trail).not.toHaveTextContent("prj-shop");
    expect(sent).toEqual([]);
  });

  it("names an environment a saved link spells env-…", async () => {
    const suffix = "d4u2b1hmuvtc73e0ldpg";
    lists.environments = [
      { id: `evm-${suffix}`, projectId: "prj-shop", name: "Staging" },
    ];
    renderAt(`/project/prj-shop/environment/env-${suffix}/settings`);

    expect(
      await screen.findByRole("button", { name: /Staging/ }),
    ).toBeInTheDocument();
  });

  it("switches types inside the environment, with its trail kept", async () => {
    const user = userEvent.setup();
    const router = renderAt(
      "/project/prj-shop/environment/evm-staging/web/new",
    );
    await user.click(
      await screen.findByRole("button", {
        name: "New Web Service: choose a service type",
      }),
    );
    expect(screen.getByRole("menuitem", { name: "Postgres" })).toHaveAttribute(
      "href",
      "/project/prj-shop/environment/evm-staging/new/database",
    );
    await user.click(screen.getByRole("menuitem", { name: "Cron Job" }));
    expect(router.state.location.pathname).toBe(
      "/project/prj-shop/environment/evm-staging/cron/new",
    );
    // replace: the type switch adds no history entry.
    expect(router.history.length).toBe(1);
    expect(
      await screen.findByRole("button", {
        name: "New Cron Job: choose a service type",
      }),
    ).toBeInTheDocument();
    expect(screen.getByRole("button", { name: /Staging/ })).toBeInTheDocument();
  });
});
