import { describe, it, expect, vi, beforeEach } from "vitest";
import { render, screen, waitFor } from "@testing-library/react";
import {
  RouterProvider,
  createRootRoute,
  createRoute,
  createMemoryHistory,
  createRouter,
} from "@tanstack/react-router";
import { Route as AliasRoute } from "../observability_.$workspaceId";
import type { WorkspaceView } from "@/features/workspaces/types";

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

async function renderAt(initialPath: string) {
  const rootRoute = createRootRoute();
  const alias = createRoute({
    getParentRoute: () => rootRoute,
    path: "/observability/$workspaceId",
    component: AliasRoute.options.component!,
  });
  const page = createRoute({
    getParentRoute: () => rootRoute,
    path: "/observability",
    component: () => <div>landed:/observability</div>,
  });
  const router = createRouter({
    routeTree: rootRoute.addChildren([alias, page]),
    history: createMemoryHistory({ initialEntries: [initialPath] }),
    context: { client: {} as never, session: null },
  });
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

describe("/observability/{workspaceId} alias (w2/128)", () => {
  it("selects the named workspace and lands on /observability keeping the hash", async () => {
    const router = await renderAt("/observability/tea-other#log-streams");
    await waitFor(() =>
      expect(router.state.location.pathname).toBe("/observability"),
    );
    expect(setCurrentWorkspaceId).toHaveBeenCalledWith("tea-other");
    expect(router.state.location.hash).toBe("log-streams");
    expect(router.history.length).toBe(1);
  });

  it("skips the selection write for the current workspace and keeps the query", async () => {
    const router = await renderAt("/observability/tea-mine?a=1#metrics-stream");
    await waitFor(() =>
      expect(router.state.location.pathname).toBe("/observability"),
    );
    expect(setCurrentWorkspaceId).not.toHaveBeenCalled();
    expect(router.state.location.searchStr).toBe("?a=1");
    expect(router.state.location.hash).toBe("metrics-stream");
  });

  it("refuses a foreign or unknown id with Access denied in place", async () => {
    const router = await renderAt("/observability/tea-foreign#log-streams");
    expect(
      await screen.findByRole("heading", { name: "Access denied" }),
    ).toBeInTheDocument();
    expect(screen.getByText("tea-foreign")).toBeInTheDocument();
    expect(router.state.location.pathname).toBe("/observability/tea-foreign");
    expect(screen.queryByText(/^landed:/)).not.toBeInTheDocument();
    expect(setCurrentWorkspaceId).not.toHaveBeenCalled();
  });

  it("does not judge the id while the membership list is loading", async () => {
    workspaceState.loading = true;
    await renderAt("/observability/tea-foreign");
    await waitFor(() =>
      expect(screen.queryByText("Access denied")).not.toBeInTheDocument(),
    );
    expect(setCurrentWorkspaceId).not.toHaveBeenCalled();
  });

  it("classifies member, foreign and failed workspace reads in the loader", async () => {
    type Loader = (ctx: unknown) => Promise<unknown>;
    const loader = AliasRoute.options.loader as unknown as Loader;
    const run = (query: ReturnType<typeof vi.fn>, id: string) =>
      loader({ context: { client: { query } }, params: { workspaceId: id } });
    const ok = vi.fn(async () => ({
      data: { workspaces: [{ id: "tea-mine" }] },
    }));
    await expect(run(ok, "tea-mine")).resolves.toEqual({
      state: "ready",
      resource: { id: "tea-mine" },
    });
    await expect(run(ok, "tea-foreign")).resolves.toEqual({
      state: "forbidden",
      joinHintWorkspaceId: "tea-foreign",
    });
    const bad = vi.fn(async () => ({
      data: undefined,
      error: new Error("Failed to fetch"),
    }));
    await expect(run(bad, "tea-mine")).resolves.toEqual({ state: "error" });
  });
});
