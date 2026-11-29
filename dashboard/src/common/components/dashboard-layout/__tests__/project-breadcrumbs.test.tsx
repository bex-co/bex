import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import {
  Outlet,
  RouterProvider,
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
} from "@tanstack/react-router";
import { beforeAll, describe, expect, it, vi } from "vitest";
import { DashboardBreadcrumbs } from "../dashboard-breadcrumbs";

// w1/m683: an environment's settings page reads Project › Environment, as
// Render's trail does; the project page at an environment's URL keeps the
// project alone, as Render's does.
vi.mock("@/features/projects/hooks/use-projects", () => ({
  useProjects: () => ({
    projects: [
      {
        id: "prj-shop",
        name: "storefront",
        ownerId: "tea-1",
        serviceIds: [],
        databaseIds: [],
        keyValueIds: [],
      },
    ],
  }),
}));

const environmentsFor = vi.hoisted(() => vi.fn());
vi.mock("@/features/environments/hooks/use-environments", () => ({
  useEnvironments: (projectId: string | null) => {
    environmentsFor(projectId);
    return {
      environments: projectId
        ? [{ id: "evm-staging", projectId, name: "Staging" }]
        : [],
    };
  },
}));

beforeAll(() => {
  if (!Element.prototype.hasPointerCapture) {
    Element.prototype.hasPointerCapture = () => false;
  }
});

function renderAt(pathname: string) {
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
  render(<RouterProvider router={router} />);
  return router;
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
