import { beforeAll, beforeEach, describe, expect, it, vi } from "vitest";
import { act, render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { ApolloProvider } from "@apollo/client/react";
import {
  RouterProvider,
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
} from "@tanstack/react-router";
import { FocusKeeper } from "@/common/components/focus-keeper";
import { ProjectPage } from "@/features/projects/pages/project-page";
import { Route as ProjectRoute } from "@/routes/project.$projectId";
import type { ResourceRow } from "@/features/projects/types";
import { codedGraphQLError } from "@/test/mocks/apollo";
import {
  databaseViews,
  keyValueViews,
  placementServer,
  serviceViews,
} from "@/test/mocks/placement-server";
import { leaveDisabled, press } from "@/test/press";

// A project's page while resources move out of the project (w1/m685): the real
// page, its route's real loader, the sections, the toolbar, the write and the
// Apollo cache, over a small server with bex-api's placement rules. Only the
// network, the lists it joins, the tables' look and the polling are stubbed.
// Every project resource is in one of its environments since w1/m764, so the
// page has no Unassigned section: a member a read still returns outside them
// is not drawn.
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
  // A read still returns one resource in the project and in no environment.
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
const headings = () =>
  [...document.querySelectorAll("section h2")].map((h) => h.textContent);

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
      <FocusKeeper />
      <RouterProvider router={router} />
    </ApolloProvider>,
  );
  await screen.findByRole("region", { name: "production" });
  await waitFor(() =>
    expect(rows("production")).toEqual(["web", "api", "db", "kv"]),
  );
  return session;
}

describe("a project's page while resources leave the project", () => {
  it("draws only its environments' sections, never a resource in none of them", async () => {
    await renderPage();
    expect(headings()).toEqual(["production"]);
    expect(document.body).not.toHaveTextContent(/Unassigned|loose/);
  });

  it("takes what left out of its section, and never lists it anywhere else", async () => {
    const user = userEvent.setup({ pointerEventsCheck: 0 });
    const session = await renderPage();

    // The page's sections and rows after every change of the page.
    const seen = new Set<string>();
    const observer = new MutationObserver(() => {
      seen.add(
        headings()
          .map((name) => `${name}: ${rows(name ?? "").join(" ")}`)
          .join("; "),
      );
    });
    observer.observe(document.body, { childList: true, subtree: true });

    // The loader cannot rerun until its session check answers.
    let answer = () => {};
    session.check = new Promise<void>((resolve) => (answer = resolve));
    const before = session.checks;

    for (const id of ["web", "db", "kv"]) {
      await user.click(screen.getByRole("checkbox", { name: `Select ${id}` }));
    }
    await user.click(screen.getByRole("button", { name: "Move" }));
    const moveDialog = await screen.findByRole("dialog", { name: "Move" });
    await user.click(
      await within(moveDialog).findByRole("button", { name: "Test" }),
    );
    await user.click(
      within(moveDialog).getByRole("button", { name: "Move 3 services" }),
    );

    await waitFor(() => expect(toast.success).toHaveBeenCalledOnce());
    await waitFor(() => expect(rows("production")).toEqual(["api"]));
    // The rerun has begun and is still waiting for its session check.
    await waitFor(() => expect(session.checks).toBe(before + 1));
    await act(async () => answer());
    await waitFor(() => expect(rows("production")).toEqual(["api"]));
    observer.disconnect();

    expect(headings()).toEqual(["production"]);
    for (const state of seen) expect(state).not.toMatch(/Unassigned|loose/);
    expect(server.projects.shop).toMatchObject({
      serviceIds: ["loose", "api"],
      databaseIds: [],
      keyValueIds: [],
    });
    // Reading the cache costs no request: the loader's first read is the only one.
    expect(server.log.filter(({ op }) => op === "Project")).toHaveLength(1);
  });
});

// Where a move leaves the keyboard. The table's own first control, Select all,
// is not in the stand-in for it: the rows' checkboxes come first here.
describe("a move by keyboard on a project's page (w3-routine/354)", () => {
  const setupUser = () => userEvent.setup({ pointerEventsCheck: 0 });
  type User = ReturnType<typeof setupUser>;
  const checkbox = (id: string) =>
    screen.getByRole("checkbox", { name: `Select ${id}` });
  const moveButton = () => screen.getByRole("button", { name: "Move" });

  /** Selects rows, opens the toolbar's Move and presses Move service. */
  async function moveOut(user: User, ids: string[]) {
    for (const id of ids) {
      act(() => checkbox(id).focus());
      await user.keyboard(" ");
    }
    await press(user, moveButton());
    const panel = await screen.findByRole("dialog", { name: "Move" });
    await press(
      user,
      await within(panel).findByRole("button", { name: "Test" }),
    );
    await press(user, within(panel).getByRole("button", { name: /^Move / }));
    leaveDisabled();
  }

  it("goes on to the control after the selection toolbar's Move, which stays off", async () => {
    const user = setupUser();
    await renderPage();
    await moveOut(user, ["web"]);
    await waitFor(() =>
      expect(rows("production")).toEqual(["api", "db", "kv"]),
    );
    await waitFor(() => expect(checkbox("api")).toHaveFocus());
    expect(moveButton()).toBeDisabled();
  });

  it("comes back to Move while a refused row is still selected", async () => {
    server.intercept = (op) =>
      op === "SetProjectServices"
        ? { error: codedGraphQLError("BUSY", {}, "busy") }
        : undefined;
    const user = setupUser();
    await renderPage();
    await moveOut(user, ["web", "db"]);
    await waitFor(() => expect(rows("production")).not.toContain("db"));
    await waitFor(() => expect(moveButton()).toHaveFocus());
    expect(moveButton()).toBeEnabled();
  });

  it("leaves the focus alone after a move by mouse", async () => {
    const user = setupUser();
    await renderPage();
    await user.click(checkbox("web"));
    await user.click(moveButton());
    const panel = await screen.findByRole("dialog", { name: "Move" });
    await user.click(
      await within(panel).findByRole("button", { name: "Test" }),
    );
    await user.click(
      within(panel).getByRole("button", { name: "Move service" }),
    );
    await waitFor(() => expect(toast.success).toHaveBeenCalledOnce());
    leaveDisabled();
    await act(() => new Promise((done) => setTimeout(done, 200)));
    expect(document.body).toHaveFocus();
  });

  it("opens the toolbar's Move on its first row, also once the projects are read late", async () => {
    const user = setupUser();
    await renderPage();
    act(() => checkbox("web").focus());
    await user.keyboard(" ");
    server.hold.add("EnvGroupScopeIndex");
    await press(user, moveButton());
    const panel = await screen.findByRole("dialog", { name: "Move" });
    expect(within(panel).getByRole("status")).toBeInTheDocument();
    expect(panel).toHaveFocus();
    server.release("EnvGroupScopeIndex");
    const first = await within(panel).findByRole("button", { name: "Test" });
    await waitFor(() => expect(first).toHaveFocus());

    await user.keyboard("{Escape}");
    await waitFor(() => expect(moveButton()).toHaveFocus());
    await user.keyboard("{Enter}");
    await waitFor(() =>
      expect(screen.getByRole("button", { name: "Test" })).toHaveFocus(),
    );
  });

  it("goes on to the list that takes an empty environment's place", async () => {
    server.environment("staging", "shop");
    const user = setupUser();
    await renderPage();
    await press(
      user,
      await screen.findByRole("button", { name: "Move existing services" }),
    );
    const dialog = await screen.findByRole("dialog", { name: "Move Services" });
    const search = within(dialog).getByRole("combobox", { name: "Services" });
    await waitFor(() => expect(search).toHaveFocus());
    await user.keyboard("api");
    await within(dialog).findByRole("option", { name: /api/ });
    await user.keyboard("{Enter}");
    await press(
      user,
      within(dialog).getByRole("button", { name: "Move service" }),
    );
    await waitFor(() => expect(rows("staging")).toEqual(["api"]));
    await waitFor(() => expect(checkbox("api")).toHaveFocus());
  });
});
