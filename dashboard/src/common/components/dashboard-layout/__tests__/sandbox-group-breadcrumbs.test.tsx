import { render, screen, within } from "@testing-library/react";
import {
  Outlet,
  RouterProvider,
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
} from "@tanstack/react-router";
import { beforeEach, describe, expect, it, vi } from "vitest";
import en from "@/i18n/resources-en";
import { DashboardBreadcrumbs } from "../dashboard-breadcrumbs";

// w3-routine/209: sandbox group detail routes fell through DashboardBreadcrumbs
// to PageBreadcrumb, rendering a static non-clickable "Sandbox Groups" span
// with no link to /sandbox-groups and no group name.
const state = vi.hoisted(() => ({
  group: null as null | {
    id: string;
    name: string;
    isDefault: boolean;
    environmentId: string | null;
  },
  loading: false,
  error: undefined as Error | undefined,
  notFound: false,
  cached: null as null | { name: string; isDefault: boolean },
  indexReady: true,
  groupCalls: [] as string[],
}));

vi.mock("@/features/sandbox-groups/hooks/use-sandbox-groups", () => ({
  useSandboxGroup: (id: string) => {
    state.groupCalls.push(id);
    return {
      group: state.group,
      loading: state.loading,
      error: state.error,
      notFound: state.notFound,
      refetch: vi.fn(),
    };
  },
  useCachedSandboxGroup: () => state.cached,
}));

vi.mock("@/features/env-groups/hooks/use-env-group-scope-index", () => {
  const environment = {
    id: "evm-staging",
    projectId: "prj-storefront",
    name: "Staging",
    serviceIds: [],
    databaseIds: [],
    keyValueIds: [],
  };
  return {
    useEnvGroupScopeIndex: () => ({
      projects: state.indexReady
        ? [
            {
              id: "prj-storefront",
              name: "Storefront",
              ownerId: "tea-one",
              serviceIds: [],
              databaseIds: [],
              keyValueIds: [],
            },
          ]
        : [],
      environments: state.indexReady ? [environment] : [],
      byId: new Map(state.indexReady ? [[environment.id, environment]] : []),
      ready: state.indexReady,
    }),
  };
});

function renderAt(pathname: string) {
  const root = createRootRoute({
    component: () => (
      <>
        <DashboardBreadcrumbs />
        <Outlet />
      </>
    ),
  });
  const routes = [
    "/sandbox-groups",
    "/sandbox-group/new",
    "/sandbox-groups/$sandboxGroupId",
    "/sandbox-groups/$sandboxGroupId/snapshots",
    "/sandbox-groups/$sandboxGroupId/images",
    "/sandbox-groups/$sandboxGroupId/settings",
  ].map((path) =>
    createRoute({
      getParentRoute: () => root,
      path,
      component: () => null,
    }),
  );
  const router = createRouter({
    routeTree: root.addChildren(routes),
    history: createMemoryHistory({ initialEntries: [pathname] }),
    context: {} as never,
  });
  return render(<RouterProvider router={router} />);
}

beforeEach(() => {
  state.group = null;
  state.loading = false;
  state.error = undefined;
  state.notFound = false;
  state.cached = null;
  state.indexReady = true;
  state.groupCalls.length = 0;
});

describe("sandbox-group breadcrumbs (w3-routine/209)", () => {
  it.each([
    "/sandbox-groups/sbg-workspace1",
    "/sandbox-groups/sbg-workspace1/snapshots",
    "/sandbox-groups/sbg-workspace1/images",
    "/sandbox-groups/sbg-workspace1/settings",
  ])(
    "renders clickable Sandbox Groups link and group name on %s",
    async (pathname) => {
      state.group = {
        id: "sbg-workspace1",
        name: "Default",
        isDefault: true,
        environmentId: null,
      };
      renderAt(pathname);

      const nav = await screen.findByRole("navigation", {
        name: "Breadcrumbs",
      });
      const link = within(nav).getByRole("link", {
        name: en["common.navSandboxGroups"],
      });
      expect(link).toHaveAttribute("href", "/sandbox-groups");
      expect(link).not.toHaveAttribute("aria-current");
      expect(link).not.toHaveAttribute("data-status");
      expect(nav).toHaveTextContent("Default");
      expect(nav).not.toHaveTextContent("sbg-workspace1");
      expect(state.groupCalls).toContain("sbg-workspace1");
    },
  );

  it("keeps the Sandbox Groups link named when its mobile label is hidden", async () => {
    state.group = {
      id: "sbg-workspace1",
      name: "Default",
      isDefault: true,
      environmentId: null,
    };
    renderAt("/sandbox-groups/sbg-workspace1");

    await screen.findByRole("navigation", { name: "Breadcrumbs" });
    const link = screen.getByRole("link", {
      name: en["common.navSandboxGroups"],
    });
    for (const span of link.querySelectorAll("span")) {
      span.style.display = "none";
    }

    expect(
      screen.getByRole("link", { name: en["common.navSandboxGroups"] }),
    ).toHaveAttribute("href", "/sandbox-groups");
  });

  it.each([
    "/sandbox-groups/sbg-scoped1",
    "/sandbox-groups/sbg-scoped1/snapshots",
    "/sandbox-groups/sbg-scoped1/images",
    "/sandbox-groups/sbg-scoped1/settings",
  ])(
    "places an environment-scoped group under its project and environment on %s",
    async (pathname) => {
      state.group = {
        id: "sbg-scoped1",
        name: "staging-runners",
        isDefault: false,
        environmentId: "evm-staging",
      };
      renderAt(pathname);

      const nav = await screen.findByRole("navigation", {
        name: "Breadcrumbs",
      });
      expect(
        within(nav).getByRole("link", { name: "Storefront" }),
      ).toBeInTheDocument();
      expect(
        within(nav).getByRole("link", { name: "Staging" }),
      ).toBeInTheDocument();
      expect(
        within(nav).queryByRole("link", {
          name: en["common.navSandboxGroups"],
        }),
      ).toBeNull();
      expect(nav).toHaveTextContent("staging-runners");
      expect(nav).not.toHaveTextContent("sbg-scoped1");
    },
  );

  it("names no project while the environment index is unresolved or unauthorized", async () => {
    state.indexReady = false;
    state.group = {
      id: "sbg-scoped1",
      name: "staging-runners",
      isDefault: false,
      environmentId: "evm-staging",
    };
    const { unmount } = renderAt("/sandbox-groups/sbg-scoped1");

    const nav = await screen.findByRole("navigation", { name: "Breadcrumbs" });
    expect(within(nav).queryByRole("link", { name: "Storefront" })).toBeNull();
    expect(
      within(nav).getByRole("link", { name: en["common.navProjects"] }),
    ).toHaveAttribute("href", "/");
    expect(nav).toHaveTextContent("staging-runners");
    unmount();

    state.indexReady = true;
    state.group = {
      id: "sbg-foreign-env",
      name: "isolated-runners",
      isDefault: false,
      environmentId: "evm-unlisted",
    };
    renderAt("/sandbox-groups/sbg-foreign-env");

    const nav2 = await screen.findByRole("navigation", { name: "Breadcrumbs" });
    expect(within(nav2).queryByRole("link", { name: "Storefront" })).toBeNull();
    expect(
      within(nav2).getByRole("link", { name: en["common.navProjects"] }),
    ).toHaveAttribute("href", "/");
    expect(nav2).toHaveTextContent("isolated-runners");
  });

  it("shows the cached group name while loading, or a skeleton on a cold read, without flashing the raw id", async () => {
    state.group = null;
    state.loading = true;
    state.cached = { name: "Default", isDefault: true };
    const { unmount } = renderAt("/sandbox-groups/sbg-warm1");

    const warmNav = await screen.findByRole("navigation", {
      name: "Breadcrumbs",
    });
    expect(
      within(warmNav).getByRole("link", {
        name: en["common.navSandboxGroups"],
      }),
    ).toHaveAttribute("href", "/sandbox-groups");
    expect(warmNav).toHaveTextContent("Default");
    expect(warmNav).not.toHaveTextContent("sbg-warm1");
    expect(warmNav.querySelector("[data-slot='skeleton']")).toBeNull();
    unmount();

    state.cached = null;
    renderAt("/sandbox-groups/sbg-cold1");

    const coldNav = await screen.findByRole("navigation", {
      name: "Breadcrumbs",
    });
    expect(
      within(coldNav).getByRole("link", {
        name: en["common.navSandboxGroups"],
      }),
    ).toHaveAttribute("href", "/sandbox-groups");
    expect(coldNav.querySelector("[data-slot='skeleton']")).toBeInTheDocument();
    expect(coldNav).not.toHaveTextContent("sbg-cold1");
  });

  it("keeps the clickable Sandbox Groups link without a stuck skeleton on settled not-found, forbidden, or error states", async () => {
    state.group = null;
    state.loading = false;
    state.notFound = true;
    state.error = new Error("not found");
    // Even if an earlier read cached the name before deletion, the settled
    // missing/error state must not show a stuck skeleton or stale name.
    state.cached = { name: "Deleted Group", isDefault: false };
    renderAt("/sandbox-groups/sbg-missing1");

    const nav = await screen.findByRole("navigation", { name: "Breadcrumbs" });
    const link = within(nav).getByRole("link", {
      name: en["common.navSandboxGroups"],
    });
    expect(link).toHaveAttribute("href", "/sandbox-groups");
    expect(link).not.toHaveAttribute("aria-current");
    // With nothing after it, it keeps its name in view.
    expect(link.querySelector(".sr-only")).toBeNull();
    expect(nav.querySelector("[data-slot='skeleton']")).toBeNull();
    expect(nav).not.toHaveTextContent("sbg-missing1");
    expect(nav).not.toHaveTextContent("Deleted Group");
  });

  it("keeps /sandbox-groups and /sandbox-group/new breadcrumbs unchanged", async () => {
    const { unmount } = renderAt("/sandbox-groups");
    const listNav = await screen.findByRole("navigation", {
      name: "Breadcrumbs",
    });
    expect(listNav).toHaveTextContent(en["common.navSandboxGroups"]);
    expect(listNav.querySelectorAll("a")).toHaveLength(0);
    unmount();

    renderAt("/sandbox-group/new");
    const newNav = await screen.findByRole("navigation", {
      name: "Breadcrumbs",
    });
    const link = within(newNav).getByRole("link", {
      name: en["common.navSandboxGroups"],
    });
    expect(link).toHaveAttribute("href", "/sandbox-groups");
    expect(link).not.toHaveAttribute("aria-current");
    expect(newNav).toHaveTextContent(en["sandboxGroups.createTitle"]);
  });
});
