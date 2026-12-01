import { beforeAll, beforeEach, describe, expect, it, vi } from "vitest";
import { act, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { ApolloProvider } from "@apollo/client/react";
import {
  RouterProvider,
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
} from "@tanstack/react-router";
import { ProjectPage } from "@/features/projects/pages/project-page";
import { Route as ProjectRoute } from "@/routes/project.$projectId";
import type { ResourceRow } from "@/features/projects/types";
import {
  databaseViews,
  keyValueViews,
  placementServer,
  serviceViews,
} from "@/test/mocks/placement-server";

// A project's page while resources move out of the project (w1/m685): the real
// page, its route's real loader, the sections, the toolbar, the write and the
// Apollo cache, over a small server with bex-api's placement rules. Only the
// network, the lists it joins, the tables' look and the polling are stubbed.
const toast = vi.hoisted(() => ({
  success: vi.fn(),
  error: vi.fn(),
  warning: vi.fn(),
}));
vi.mock("sonner", () => ({ toast }));
vi.mock("@/common/lib/polling", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@/common/lib/polling")>()),
  RESOURCE_POLL_INTERVAL_MS: 0,
}));
vi.mock("@/features/workspaces/context", async () => {
  const { mockWorkspaceContext } = await import("@/test/mocks/workspace");
  return mockWorkspaceContext();
});
vi.mock("@/features/workspaces/context/hooks", async () => {
  const { mockWorkspaceContext } = await import("@/test/mocks/workspace");
  return mockWorkspaceContext();
});
vi.mock("@/features/environments/components/environment-menu", () => ({
  EnvironmentMenu: () => null,
}));
vi.mock(
  "@/features/build-sources/components/project-build-sources-section",
  () => ({ ProjectBuildSourcesSection: () => null }),
);
vi.mock("@/features/services/hooks/use-service-lifecycle", () => ({
  useServiceLifecycle: () => ({ pending: null, run: vi.fn() }),
}));
const catalog = vi.hoisted(() => ({ current: {} as Record<string, unknown> }));
vi.mock("@/features/projects/hooks/use-project-resource-catalog", () => ({
  useProjectResourceCatalog: () => catalog.current,
}));
vi.mock("@/features/projects/components/resource-table", async () => {
  const { resourceSelectionKey } = await import("@/features/projects/types");
  return {
    ResourceTable: ({
      rows,
      selectedKeys,
      onSelectedKeysChange,
    }: {
      rows: ResourceRow[];
      selectedKeys?: ReadonlySet<string>;
      onSelectedKeysChange?: (keys: Set<string>) => void;
    }) => (
      <ul>
        {rows.map((row) => (
          <li key={row.id}>
            {row.id}
            {onSelectedKeysChange ? (
              <input
                type="checkbox"
                aria-label={`Select ${row.id}`}
                checked={selectedKeys?.has(resourceSelectionKey(row)) ?? false}
                onChange={() =>
                  onSelectedKeysChange(
                    new Set([
                      ...(selectedKeys ?? []),
                      resourceSelectionKey(row),
                    ]),
                  )
                }
              />
            ) : null}
          </li>
        ))}
      </ul>
    ),
  };
});

beforeAll(() => {
  Element.prototype.hasPointerCapture ??= () => false;
  Element.prototype.scrollIntoView ??= () => undefined;
});

let server: ReturnType<typeof placementServer>;
beforeEach(() => {
  for (const mock of Object.values(toast)) mock.mockReset();
  catalog.current = {
    services: serviceViews("web", "api", "loose"),
    databases: databaseViews("db"),
    keyValues: keyValueViews("kv"),
    refetchServices: vi.fn(),
    catalog: { pending: [], failed: [], retry: vi.fn() },
  };
  server = placementServer();
  // One resource really is in the project and in no environment.
  server.project("shop", { serviceIds: ["loose"] });
  server.environment("production", "shop", {
    serviceIds: ["web", "api"],
    databaseIds: ["db"],
    keyValueIds: ["kv"],
  });
});

// By its heading, not its role: while a picker is open the page behind it is
// hidden, and a role query then misses sections that are on it.
const rows = (name: string) =>
  [...document.querySelectorAll("section")]
    .filter((section) => section.querySelector("h2")?.textContent === name)
    .flatMap((section) => [...section.querySelectorAll("li")])
    .map((item) => item.textContent);

async function renderPage() {
  const client = server.client();
  // The session check a run of the loader waits for, unless the browser asked
  // within the last minute.
  const session = { check: Promise.resolve() as Promise<unknown>, checks: 0 };
  const root = createRootRoute();
  const project = createRoute({
    getParentRoute: () => root,
    path: "/project/$projectId",
    beforeLoad: async () => {
      session.checks += 1;
      await session.check;
    },
    loader: (ctx) =>
      (ProjectRoute.options.loader as (c: unknown) => unknown)({
        ...ctx,
        context: { client },
      }),
  });
  const overview = createRoute({
    getParentRoute: () => project,
    id: "_overview",
    component: ProjectPage,
  });
  const index = createRoute({ getParentRoute: () => overview, path: "/" });
  const router = createRouter({
    routeTree: root.addChildren([
      project.addChildren([overview.addChildren([index])]),
    ]),
    history: createMemoryHistory({ initialEntries: ["/project/shop"] }),
  });
  render(
    <ApolloProvider client={client}>
      <RouterProvider router={router} />
    </ApolloProvider>,
  );
  await screen.findByRole("region", { name: "production" });
  await waitFor(() => expect(rows("Unassigned")).toEqual(["loose"]));
  return session;
}

describe("a project's page while resources leave the project", () => {
  it("never lists what left as Unassigned, even before the loader reruns", async () => {
    const user = userEvent.setup({ pointerEventsCheck: 0 });
    const session = await renderPage();

    // What Unassigned lists after every change of the page.
    const listed = new Set<string>();
    const observer = new MutationObserver(() => {
      listed.add(rows("Unassigned").join(" "));
    });
    observer.observe(document.body, { childList: true, subtree: true });

    // The loader cannot rerun until its session check answers.
    let answer = () => {};
    session.check = new Promise<void>((resolve) => (answer = resolve));
    const before = session.checks;

    for (const id of ["web", "db", "kv"]) {
      await user.click(screen.getByRole("checkbox", { name: `Select ${id}` }));
    }
    await user.click(
      screen.getByRole("combobox", {
        name: "Move selected resources to environment",
      }),
    );
    await user.click(await screen.findByRole("option", { name: "Test" }));
    await user.click(screen.getByRole("button", { name: "Move" }));

    await waitFor(() => expect(toast.success).toHaveBeenCalledOnce());
    await waitFor(() => expect(rows("production")).toEqual(["api"]));
    // The rerun has begun and is still waiting for its session check.
    await waitFor(() => expect(session.checks).toBe(before + 1));
    expect(rows("Unassigned")).toEqual(["loose"]);

    await act(async () => answer());
    await waitFor(() => expect(rows("Unassigned")).toEqual(["loose"]));
    observer.disconnect();
    expect([...listed]).toEqual(["loose"]);
    expect(server.projects.shop).toMatchObject({
      serviceIds: ["loose", "api"],
      databaseIds: [],
      keyValueIds: [],
    });
    // Reading the cache costs no request: the loader's first read is the only one.
    expect(server.log.filter(({ op }) => op === "Project")).toHaveLength(1);
  });
});
