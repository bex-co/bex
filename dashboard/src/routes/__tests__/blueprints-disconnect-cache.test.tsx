import { afterEach, describe, expect, it, vi } from "vitest";
import type { ReactNode } from "react";
import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import {
  RouterProvider,
  createMemoryHistory,
  createRootRouteWithContext,
  createRoute,
  createRouter,
  type RouteComponent,
} from "@tanstack/react-router";
import { ApolloClient, ApolloLink, InMemoryCache } from "@apollo/client";
import { ApolloProvider } from "@apollo/client/react";
import { Observable } from "rxjs";
import { apolloCacheConfig } from "@/common/apollo/cache";
import { apolloDefaultOptions } from "@/common/apollo/default-options";
import { resetOwnDeletesForTests } from "@/common/lib/own-delete";
import { BlueprintsPage } from "@/features/blueprints/pages/blueprints-page";
import { Route as BlueprintsRoute } from "../blueprints";
import { Route as LayoutRoute } from "../blueprints.$blueprintId";
import { Route as SettingsRoute } from "../blueprints.$blueprintId.settings";

// w3/153: /blueprints is the parent route of every /blueprints/<id>/* page,
// so returning to /blueprints after Disconnect Blueprint is a `stay` whose
// loader and useBlueprints both read cache-first. Without evicting the
// disconnected Blueprint and ROOT_QUERY.blueprints on success, /blueprints
// kept listing the gone Blueprint until reload.

vi.mock("@/common/components/dashboard-layout", () => ({
  DashboardLayout: ({ children }: { children: ReactNode }) => (
    <main>{children}</main>
  ),
}));

vi.mock("@/features/workspaces/context/hooks", () => ({
  useWorkspace: () => ({
    workspaces: [{ id: "tea-1", name: "Canary" }],
    loading: false,
    currentWorkspaceId: "tea-1",
    setCurrentWorkspaceId: vi.fn(),
  }),
}));

vi.mock("@/features/services/hooks/use-repo-branches", () => ({
  useRepoBranches: () => ({ branches: ["main"], loading: false }),
}));

vi.mock("@/features/blueprints/hooks/use-blueprint-name-exists", () => ({
  useBlueprintNameExists: () => ({ taken: false, checking: false }),
}));

vi.mock("@/features/blueprints/hooks/use-validate-blueprint", () => ({
  useValidateBlueprint: () => ({
    validate: vi.fn(async () => null),
    result: null,
    loading: false,
  }),
}));

vi.mock("@/features/blueprints/hooks/use-update-blueprint", () => ({
  useUpdateBlueprint: () => ({
    update: vi.fn(async () => ({ ok: true as const })),
    busy: false,
  }),
}));

vi.mock("@/features/blueprints/hooks/use-plan-blueprint-sync", () => ({
  usePlanBlueprintSync: () => ({
    plan: vi.fn(async () => ({ status: "planned" as const, syncId: "exe-1" })),
    busy: false,
  }),
}));

interface WireBlueprint {
  __typename: "Blueprint";
  id: string;
  name: string;
  ownerId: string;
  resourceSuffix: string;
  repo: string;
  branch: string;
  path: string;
  autoSync: boolean;
  manifest: string;
  status: string;
  lastSync: string | null;
  resources: Array<{
    __typename: "BlueprintResource";
    id: string;
    name: string;
    type: string;
  }>;
  createdAt: string;
  updatedAt: string;
}

function wireBlueprint(
  id: string,
  name: string,
  overrides: Partial<WireBlueprint> = {},
): WireBlueprint {
  return {
    __typename: "Blueprint",
    id,
    name,
    ownerId: "tea-1",
    resourceSuffix: "",
    repo: `https://github.com/example/${name}`,
    branch: "main",
    path: "render.yaml",
    autoSync: true,
    manifest: "services: []",
    status: "paused",
    lastSync: null,
    resources: [],
    createdAt: "2026-11-27T00:00:00Z",
    updatedAt: "2026-11-27T00:00:00Z",
    ...overrides,
  };
}

function createStatefulClient(
  initial: WireBlueprint[],
  { refuseDisconnect }: { refuseDisconnect?: boolean } = {},
) {
  let rows = [...initial];
  const ops: string[] = [];

  const link = new ApolloLink(
    (operation) =>
      new Observable<ApolloLink.Result>((observer) => {
        const op = operation.operationName ?? "";
        ops.push(op);

        if (op === "Blueprints") {
          observer.next({ data: { blueprints: [...rows] } });
          observer.complete();
          return;
        }
        if (op === "Blueprint") {
          const id = String(operation.variables["id"] ?? "");
          const found = rows.find((bp) => bp.id === id) ?? null;
          observer.next(
            found
              ? { data: { blueprint: found } }
              : {
                  data: { blueprint: null },
                  errors: [
                    {
                      message: "blueprint not found",
                      extensions: { code: "NOT_FOUND" },
                    },
                  ],
                },
          );
          observer.complete();
          return;
        }
        if (op === "DisconnectBlueprint") {
          if (refuseDisconnect) {
            observer.next({
              data: null,
              errors: [
                {
                  message: "a sync is currently applying",
                  extensions: { code: "BLUEPRINT_SYNC_BUSY" },
                },
              ],
            });
            observer.complete();
            return;
          }
          const id = String(operation.variables["id"] ?? "");
          rows = rows.filter((bp) => bp.id !== id);
          observer.next({ data: { disconnectBlueprint: true } });
          observer.complete();
          return;
        }

        observer.error(new Error(`unexpected GraphQL operation: ${op}`));
      }),
  );

  const client = new ApolloClient({
    cache: new InMemoryCache(apolloCacheConfig),
    link,
    defaultOptions: apolloDefaultOptions,
  });

  return { client, ops };
}

function callLoader(loader: unknown, arg: unknown): unknown {
  return typeof loader === "function" ? loader(arg) : undefined;
}

function renderBlueprintsTree(client: ApolloClient, initialHref: string) {
  const rootRoute = createRootRouteWithContext<{
    client: ApolloClient;
    workspaceId: string | null;
  }>()();
  const listRoute = createRoute({
    getParentRoute: () => rootRoute,
    path: "/blueprints",
    loader: ({ context, cause }) =>
      callLoader(BlueprintsRoute.options.loader, { context, cause }),
    component: BlueprintsPage,
  });
  const detailLayout = createRoute({
    getParentRoute: () => listRoute,
    path: "/$blueprintId",
    loader: ({ context, params, cause }) =>
      callLoader(LayoutRoute.options.loader, { context, params, cause }),
    component: LayoutRoute.options.component as RouteComponent,
  });
  const settingsRoute = createRoute({
    getParentRoute: () => detailLayout,
    path: "/settings",
    component: SettingsRoute.options.component as RouteComponent,
  });

  const router = createRouter({
    routeTree: rootRoute.addChildren([
      listRoute.addChildren([detailLayout.addChildren([settingsRoute])]),
    ]),
    history: createMemoryHistory({ initialEntries: [initialHref] }),
    context: { client, workspaceId: "tea-1" },
  });

  render(
    <ApolloProvider client={client}>
      <RouterProvider router={router} />
    </ApolloProvider>,
  );
  return router;
}

afterEach(() => {
  resetOwnDeletesForTests();
});

describe("Disconnect Blueprint cache eviction (w3/153)", () => {
  it("drops the disconnected Blueprint from /blueprints when the list was cached by the parent route", async () => {
    const { client, ops } = createStatefulClient([
      wireBlueprint("exs-drop", "qa-drop-me"),
      wireBlueprint("exs-keep", "qa-keep-me"),
    ]);
    const user = userEvent.setup();
    const router = renderBlueprintsTree(
      client,
      "/blueprints/exs-drop/settings",
    );

    // Settings opened under the /blueprints parent route, caching the list.
    expect(
      await screen.findByRole("heading", { level: 1, name: "qa-drop-me" }),
    ).toBeInTheDocument();
    expect(ops.filter((op) => op === "Blueprints")).toHaveLength(1);
    expect(client.cache.extract()).toHaveProperty("Blueprint:exs-drop");
    expect(client.cache.extract()).toHaveProperty("Blueprint:exs-keep");

    await user.click(
      screen.getByRole("button", { name: "Disconnect Blueprint" }),
    );
    await user.click(
      within(await screen.findByRole("alertdialog")).getByRole("button", {
        name: "Disconnect Blueprint",
      }),
    );

    // /blueprints opens with only the remaining Blueprints, fetched fresh.
    expect(await screen.findByText("qa-keep-me")).toBeInTheDocument();
    expect(router.state.location.pathname).toBe("/blueprints");
    expect(screen.queryByText("qa-drop-me")).not.toBeInTheDocument();
    expect(ops.filter((op) => op === "Blueprints")).toHaveLength(2);
    expect(client.cache.extract()).not.toHaveProperty("Blueprint:exs-drop");
  });

  it("shows the empty state when the last Blueprint is disconnected", async () => {
    const { client, ops } = createStatefulClient([
      wireBlueprint("exs-only", "qa-only-one"),
    ]);
    const user = userEvent.setup();
    const router = renderBlueprintsTree(
      client,
      "/blueprints/exs-only/settings",
    );

    expect(
      await screen.findByRole("heading", { level: 1, name: "qa-only-one" }),
    ).toBeInTheDocument();

    await user.click(
      screen.getByRole("button", { name: "Disconnect Blueprint" }),
    );
    await user.click(
      within(await screen.findByRole("alertdialog")).getByRole("button", {
        name: "Disconnect Blueprint",
      }),
    );

    expect(
      await screen.findByText(
        "You haven't created any Blueprint instances yet.",
      ),
    ).toBeInTheDocument();
    expect(router.state.location.pathname).toBe("/blueprints");
    expect(screen.queryByText("qa-only-one")).not.toBeInTheDocument();
    expect(ops.filter((op) => op === "Blueprints")).toHaveLength(2);
    expect(client.cache.extract()).not.toHaveProperty("Blueprint:exs-only");
  });

  it("keeps the cached Blueprint and list when disconnect is refused", async () => {
    const { client, ops } = createStatefulClient(
      [
        wireBlueprint("exs-drop", "qa-drop-me"),
        wireBlueprint("exs-keep", "qa-keep-me"),
      ],
      { refuseDisconnect: true },
    );
    const user = userEvent.setup();
    const router = renderBlueprintsTree(
      client,
      "/blueprints/exs-drop/settings",
    );

    expect(
      await screen.findByRole("heading", { level: 1, name: "qa-drop-me" }),
    ).toBeInTheDocument();

    await user.click(
      screen.getByRole("button", { name: "Disconnect Blueprint" }),
    );
    const dialog = await screen.findByRole("alertdialog");
    await user.click(
      within(dialog).getByRole("button", { name: "Disconnect Blueprint" }),
    );

    expect(
      await within(dialog).findByText(/sync is currently applying/i),
    ).toBeInTheDocument();
    expect(router.state.location.pathname).toBe(
      "/blueprints/exs-drop/settings",
    );
    expect(client.cache.extract()).toHaveProperty("Blueprint:exs-drop");
    expect(ops.filter((op) => op === "Blueprints")).toHaveLength(1);
  });
});
