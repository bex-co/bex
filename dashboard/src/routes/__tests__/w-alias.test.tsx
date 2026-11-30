import { describe, it, expect, vi, beforeEach } from "vitest";
import { renderToStaticMarkup } from "react-dom/server";
import { render, screen, waitFor } from "@testing-library/react";
import {
  HeadContent,
  Outlet,
  RouterProvider,
  createRootRoute,
  createRoute,
  createMemoryHistory,
  createRouter,
} from "@tanstack/react-router";
import { ServerError } from "@apollo/client/errors";
import { Route as WAliasRoute } from "../w.$";
import type { WorkspaceView } from "@/features/workspaces/types";

// The alias selects the switcher's workspace from the URL — mock the context
// seam it drives.
const setCurrentWorkspaceId = vi.fn();
const workspaceState: {
  workspaces: WorkspaceView[];
  loading: boolean;
  currentWorkspaceId: string | null;
} = { workspaces: [], loading: false, currentWorkspaceId: null };
vi.mock("@/features/workspaces/context/hooks", () => ({
  useWorkspace: () => ({ ...workspaceState, setCurrentWorkspaceId }),
}));

function ws(id: string): WorkspaceView {
  return { id, name: id, plan: "hobby", createdAt: null } as WorkspaceView;
}

/** Mounts the real /w/$ component (not the beforeLoad — the id-less forms
 *  redirect there; these tests cover the NAMED-id flow) plus stub landings. */
async function renderAt(initialPath: string) {
  const rootRoute = createRootRoute();
  const alias = createRoute({
    getParentRoute: () => rootRoute,
    path: "/w/$",
    component: WAliasRoute.options.component!,
  });
  const landings = [
    "/workspace/settings",
    "/billing",
    "/billing/update-plan",
    "/billing/update-plan-confirm",
    "/billing/update-plan-preview",
  ].map((path) =>
    createRoute({
      getParentRoute: () => rootRoute,
      path,
      component: () => <div>landed:{path}</div>,
    }),
  );
  const home = createRoute({
    getParentRoute: () => rootRoute,
    path: "/",
    component: () => <div>landed:/</div>,
  });
  const router = createRouter({
    routeTree: rootRoute.addChildren([alias, home, ...landings]),
    history: createMemoryHistory({ initialEntries: [initialPath] }),
    context: { client: {} as never, session: null },
  });
  // Resolve the cold route import before polling its navigation effect.
  await router.load();
  render(<RouterProvider router={router} />);
  return router;
}

beforeEach(() => {
  workspaceState.workspaces = [ws("tea-mine"), ws("tea-other")];
  workspaceState.loading = false;
  workspaceState.currentWorkspaceId = "tea-mine";
  setCurrentWorkspaceId.mockReset();
});

describe("/w/{tea-id} alias (w1/m45)", () => {
  it("selects a member workspace from the URL and lands on settings", async () => {
    const router = await renderAt("/w/tea-other/settings");
    await waitFor(() =>
      expect(router.state.location.pathname).toBe("/workspace/settings"),
    );
    expect(setCurrentWorkspaceId).toHaveBeenCalledWith("tea-other");
    // replace, not push: the alias must not stack a history entry.
    expect(router.history.length).toBe(1);
  });

  it("lands billing on bex's own /billing page (renamed w5/m70)", async () => {
    const router = await renderAt("/w/tea-mine/billing");
    await waitFor(() =>
      expect(router.state.location.pathname).toBe("/billing"),
    );
  });

  it("lands the bare workspace root on the overview", async () => {
    const router = await renderAt("/w/tea-other");
    await waitFor(() => expect(router.state.location.pathname).toBe("/"));
    expect(setCurrentWorkspaceId).toHaveBeenCalledWith("tea-other");
  });

  // w3/m706: a workspace the caller is not in draws Access denied in place,
  // with its id; never a selection change, and never a silent landing on the
  // caller's own settings.
  it("refuses a foreign workspace id with Access denied in place, never the caller's own settings", async () => {
    const router = await renderAt("/w/tea-foreign/settings");
    expect(
      await screen.findByRole("heading", { name: "Access denied" }),
    ).toBeInTheDocument();
    expect(screen.getByText("tea-foreign")).toBeInTheDocument();
    expect(router.state.location.pathname).toBe("/w/tea-foreign/settings");
    expect(screen.queryByText(/^landed:/)).not.toBeInTheDocument();
    expect(setCurrentWorkspaceId).not.toHaveBeenCalled();
  });

  it("does not judge the id while the membership list is loading", async () => {
    workspaceState.loading = true;
    await renderAt("/w/tea-foreign/settings");
    await waitFor(() =>
      expect(screen.queryByText("Access denied")).not.toBeInTheDocument(),
    );
    expect(setCurrentWorkspaceId).not.toHaveBeenCalled();
  });

  it("skips the redundant selection write when the URL names the current workspace", async () => {
    const router = await renderAt("/w/tea-mine/settings");
    await waitFor(() =>
      expect(router.state.location.pathname).toBe("/workspace/settings"),
    );
    expect(setCurrentWorkspaceId).not.toHaveBeenCalled();
  });

  // w3/147: `/w/<tea-id>/settings#…` and `/w/<tea-id>/billing#…` keep the
  // incoming hash and query across the workspace switch, as `/w/settings` does.
  it.each([
    [
      "/w/tea-other/settings#team-members",
      "/workspace/settings",
      "",
      "team-members",
    ],
    [
      "/w/tea-other/settings?a=1#audit-logs",
      "/workspace/settings",
      "?a=1",
      "audit-logs",
    ],
    [
      "/w/tea-other/billing?x=1#unbilled-charges",
      "/billing",
      "?x=1",
      "unbilled-charges",
    ],
  ])("keeps query and hash for %s", async (from, pathname, searchStr, hash) => {
    const router = await renderAt(from);
    await waitFor(() => expect(router.state.location.pathname).toBe(pathname));
    expect(setCurrentWorkspaceId).toHaveBeenCalledWith("tea-other");
    expect(router.state.location.searchStr).toBe(searchStr);
    expect(router.state.location.hash).toBe(hash);
    expect(router.history.length).toBe(1);
  });
});

// w3/m708: Render's `/w/<id>/billing/update-plan` forms open bex's plan pages
// for that workspace, with the query kept, and return to Billing when they
// name no `next`, as Render's `/w/` form does.
describe("/w/{tea-id}/billing plan pages (w3/m708)", () => {
  it.each([
    ["update-plan", "/billing/update-plan"],
    ["update-plan-confirm", "/billing/update-plan-confirm"],
    ["update-plan-preview", "/billing/update-plan-preview"],
  ])("opens /billing/%s with the query kept", async (page, landing) => {
    const router = await renderAt(
      `/w/tea-other/billing/${page}?plan=pro&next=%2Fwebhooks`,
    );
    await waitFor(() => expect(router.state.location.pathname).toBe(landing));
    expect(setCurrentWorkspaceId).toHaveBeenCalledWith("tea-other");
    expect(router.state.location.search).toEqual({
      plan: "professional",
      next: "/webhooks",
    });
    expect(router.state.location.state.afterPlanUpdate).toBe("/billing");
    expect(router.history.length).toBe(1);
  });

  it("opens /billing/update-plan with query and hash kept", async () => {
    const router = await renderAt(
      "/w/tea-other/billing/update-plan?plan=pro#plans",
    );
    await waitFor(() =>
      expect(router.state.location.pathname).toBe("/billing/update-plan"),
    );
    expect(router.state.location.search).toEqual({ plan: "professional" });
    expect(router.state.location.hash).toBe("plans");
  });

  it("lands any other billing sub-page on Billing", async () => {
    const router = await renderAt("/w/tea-mine/billing/invoices");
    await waitFor(() =>
      expect(router.state.location.pathname).toBe("/billing"),
    );
  });
});

// w3/171: /w/<id> checks membership in its route loader so SSR paints Access
// denied and its title directly instead of the Workspace Settings skeleton.
describe("/w/{tea-id} SSR loader and first paint (w3/171)", () => {
  type AliasLoader = (ctx: {
    context: {
      client: { query: ReturnType<typeof vi.fn> };
    };
    params: { _splat?: string };
  }) => Promise<unknown>;

  it("classifies member, foreign, unauthenticated, and failed workspace reads", async () => {
    const loader = WAliasRoute.options.loader as unknown as AliasLoader;

    const memberQuery = vi.fn(async () => ({
      data: { workspaces: [{ id: "tea-mine" }] },
    }));
    await expect(
      loader({
        context: { client: { query: memberQuery } },
        params: { _splat: "tea-mine/settings" },
      }),
    ).resolves.toEqual({ state: "ready", resource: { id: "tea-mine" } });

    const foreignQuery = vi.fn(async () => ({
      data: { workspaces: [{ id: "tea-mine" }], organizations: [] },
    }));
    await expect(
      loader({
        context: { client: { query: foreignQuery } },
        params: { _splat: "tea-foreign/settings" },
      }),
    ).resolves.toEqual({
      state: "forbidden",
      joinHintWorkspaceId: "tea-foreign",
    });

    const unauthQuery = vi.fn(async () => ({
      data: undefined,
      error: new ServerError("status 401", {
        response: new Response(null, { status: 401 }),
        bodyText: "",
      }),
    }));
    await expect(
      loader({
        context: { client: { query: unauthQuery } },
        params: { _splat: "tea-foreign/settings" },
      }),
    ).resolves.toEqual({ state: "unauthenticated" });

    const failedQuery = vi.fn(async () => ({
      data: undefined,
      error: new Error("Failed to fetch"),
    }));
    await expect(
      loader({
        context: { client: { query: failedQuery } },
        params: { _splat: "tea-foreign/settings" },
      }),
    ).resolves.toEqual({ state: "error" });
  });

  it("renders Access denied and its title in server HTML even while client workspace state is still loading", async () => {
    workspaceState.workspaces = [];
    workspaceState.loading = true;
    const query = vi.fn(async () => ({
      data: { workspaces: [{ id: "tea-mine" }], organizations: [] },
    }));
    const rootRoute = createRootRoute({
      component: () => (
        <html lang="en">
          <head>
            <HeadContent />
          </head>
          <body>
            <Outlet />
          </body>
        </html>
      ),
    });
    const alias = createRoute({
      getParentRoute: () => rootRoute,
      path: "/w/$",
      loader: ({ context, params }) =>
        (WAliasRoute.options.loader as unknown as AliasLoader)({
          context: context as { client: { query: ReturnType<typeof vi.fn> } },
          params,
        }),
      head: (ctx) =>
        (
          WAliasRoute.options.head as unknown as (args: unknown) => {
            meta: Array<{ title?: string }>;
          }
        )(ctx),
      component: WAliasRoute.options.component!,
    });
    const router = createRouter({
      routeTree: rootRoute.addChildren([alias]),
      history: createMemoryHistory({
        initialEntries: ["/w/tea-foreign/settings"],
      }),
      context: { client: { query } as never, session: null },
      isServer: true,
    });
    await router.load();
    const html = renderToStaticMarkup(<RouterProvider router={router} />);

    expect(html).toContain("<title>Access denied ・ bex Dashboard</title>");
    expect(html).toContain('data-resource-state="access-denied"');
    expect(html).toContain("Access denied");
    expect(html).toContain("tea-foreign");
    expect(html).not.toContain("workspace-alias-destination");
  });
});
