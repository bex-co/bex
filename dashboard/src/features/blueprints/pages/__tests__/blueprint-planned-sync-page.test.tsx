import { describe, expect, it, vi } from "vitest";
import { act, cleanup, render, screen } from "@testing-library/react";
import {
  RouterProvider,
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
  type RouterHistory,
} from "@tanstack/react-router";
import { BlueprintPlannedSyncPage } from "@/features/blueprints/pages/blueprint-sync-page";
import { NO_CHANGES_PLAN_STATE } from "@/features/blueprints/lib/manual-sync";

// w3/m678: `/blueprints/<id>/sync` with no sync id, opened by Manual sync with
// a plan that has no changes in the navigation's state.

vi.mock("@/features/blueprints/lib/blueprint-detail", () => ({
  useBlueprintDetail: () => ({
    blueprint: { id: "exs-1", ownerId: "tea-1", resources: [] },
    linkId: "exs-1",
  }),
}));

const UP_TO_DATE = "Resources already up to date";

/** The page with the pages it leaves for, over `history`. Settings finishes
 *  loading when `settingsLoad` does. */
function pageRouter(
  history: RouterHistory,
  settingsLoad: Promise<void> = Promise.resolve(),
) {
  const root = createRootRoute();
  const planned = createRoute({
    getParentRoute: () => root,
    path: "/blueprints/$blueprintId/sync/",
    component: BlueprintPlannedSyncPage,
  });
  const syncs = createRoute({
    getParentRoute: () => root,
    path: "/blueprints/$blueprintId/syncs",
    component: () => <p>syncs</p>,
  });
  const settings = createRoute({
    getParentRoute: () => root,
    path: "/blueprints/$blueprintId/settings",
    loader: () => settingsLoad,
    component: () => <p>settings</p>,
  });
  return createRouter({
    routeTree: root.addChildren([planned, syncs, settings]),
    history,
    context: { client: {} as never, session: null },
  });
}

/** The page, opened from Syncs as Manual sync opens it. */
async function openPlanned(settingsLoad?: Promise<void>) {
  const router = pageRouter(
    createMemoryHistory({ initialEntries: ["/blueprints/exs-1/syncs"] }),
    settingsLoad,
  );
  render(<RouterProvider router={router} />);
  await screen.findByText("syncs");
  await act(() =>
    router.navigate({
      to: "/blueprints/$blueprintId/sync",
      params: { blueprintId: "exs-1" },
      state: NO_CHANGES_PLAN_STATE,
    } as never),
  );
  await screen.findByText(UP_TO_DATE);
  return router;
}

describe("the page of a plan with no changes (w3/m678)", () => {
  it("stays on screen while the page a link asked for loads, then gives way to it", async () => {
    let loaded = () => {};
    const router = await openPlanned(
      new Promise((resolve) => (loaded = resolve)),
    );

    let left: Promise<void> | undefined;
    await act(async () => {
      left = router.navigate({
        to: "/blueprints/$blueprintId/settings",
        params: { blueprintId: "exs-1" },
      } as never);
    });
    expect(router.state.location.pathname).toBe("/blueprints/exs-1/settings");
    expect(screen.getByText(UP_TO_DATE)).toBeVisible();

    await act(async () => {
      loaded();
      await left;
    });
    expect(await screen.findByText("settings")).toBeVisible();
    expect(router.state.location.pathname).toBe("/blueprints/exs-1/settings");
  });

  it("shows the plan again after a reload", async () => {
    const { history } = await openPlanned();
    cleanup();

    const reloaded = pageRouter(history);
    render(<RouterProvider router={reloaded} />);
    expect(await screen.findByText(UP_TO_DATE)).toBeVisible();
    expect(reloaded.state.location.pathname).toBe("/blueprints/exs-1/sync");
  });

  it("goes to Syncs when nothing was handed over", async () => {
    const router = pageRouter(
      createMemoryHistory({ initialEntries: ["/blueprints/exs-1/sync"] }),
    );
    render(<RouterProvider router={router} />);
    expect(await screen.findByText("syncs")).toBeVisible();
    expect(router.state.location.pathname).toBe("/blueprints/exs-1/syncs");
  });
});
