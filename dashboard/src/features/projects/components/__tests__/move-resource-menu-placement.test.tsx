import { beforeAll, beforeEach, describe, expect, it, vi } from "vitest";
import { act, render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { ApolloProvider } from "@apollo/client/react";
import {
  RouterProvider,
  createMemoryHistory,
  createRootRoute,
  createRouter,
} from "@tanstack/react-router";
import type { ReactNode } from "react";
import { EnvironmentsPanel } from "@/features/environments/components/environments-panel";
import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";
import { useGroupedResources } from "@/features/projects/hooks/use-grouped-resources";
import { useProjects } from "@/features/projects/hooks/use-projects";
import { ResourceTable } from "@/features/projects/components/resource-table";
import type { ResourceRow } from "@/features/projects/types";
import { codedGraphQLError } from "@/test/mocks/apollo";
import { mockCapabilities } from "@/test/mocks/capabilities";
import {
  databaseViews,
  keyValueViews,
  placementServer,
  serviceViews,
} from "@/test/mocks/placement-server";

// Render's row menu Move (w1/m764): the real service, Postgres and Key Value
// row menus, the Overview's ungrouped list as the home page groups it, two
// projects' pages with their sections, and the Apollo cache, over a small
// server with bex-api's placement rules. Only the network, the tables' look,
// the action projections and the polling are stubbed.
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
vi.mock("@/features/capabilities/hooks/use-resource-actions", async () => {
  const { mockAllowedResourceActions } =
    await import("@/test/mocks/resource-actions");
  return mockAllowedResourceActions();
});
vi.mock("@/features/environments/components/environment-menu", () => ({
  EnvironmentMenu: () => null,
}));
// Each row is its name and the kind's real row menu.
vi.mock("@/features/projects/components/resource-table", async () => {
  const { ServiceRowActions } =
    await import("@/features/services/components/service-row-actions");
  const { DatabaseRowActions } =
    await import("@/features/databases/components/database-row-actions");
  const { KeyValueRowActions } =
    await import("@/features/keyvalue/components/key-value-row-actions");
  const actions = (row: ResourceRow) => {
    if (row.service) {
      return (
        <ServiceRowActions
          service={row.service}
          pending={null}
          onRun={async () => ({ status: "success" as const })}
        />
      );
    }
    if (row.database) return <DatabaseRowActions database={row.database} />;
    if (row.keyValue) return <KeyValueRowActions keyValue={row.keyValue} />;
    return null;
  };
  return {
    ResourceTable: ({ rows }: { rows: ResourceRow[] }) => (
      <ul>
        {rows.map((row) => (
          <li key={row.id}>
            <span data-row>{row.id}</span>
            {actions(row)}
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

const services = serviceViews("api", "web", "cron", "loose");
const databases = databaseViews("shop-db", "loose-db");
const keyValues = keyValueViews("shop-kv", "loose-kv");

let server: ReturnType<typeof placementServer>;
beforeEach(() => {
  for (const mock of Object.values(toast)) mock.mockReset();
  vi.mocked(useCapabilities).mockReturnValue(mockCapabilities());
  server = placementServer();
  server.project("shop");
  server.project("tools");
  server.environment("staging", "shop", {
    serviceIds: ["api"],
    databaseIds: ["shop-db"],
    keyValueIds: ["shop-kv"],
  });
  server.environment("production", "shop", { serviceIds: ["web"] });
  server.environment("ops", "tools", { serviceIds: ["cron"] });
  server.environment("vault", "tools", { protectedStatus: "protected" });
});

/** The Overview's ungrouped list, grouped as the home page groups it; its
 *  rows carry the same menus as a section's. */
function Overview() {
  const { projects } = useProjects();
  const { ungrouped } = useGroupedResources({
    projects,
    services,
    databases,
    keyValues,
    sandboxGroups: [],
  });
  return (
    <section aria-label="Overview">
      <ResourceTable
        rows={ungrouped}
        servicePending={null}
        onRunServiceAction={vi.fn()}
      />
    </section>
  );
}

/** The Overview and two projects' pages at once, or the Overview alone, which
 *  a row that moves into a project leaves. */
async function renderPages({ overviewOnly = false } = {}) {
  const client = server.client();
  const panel = (projectId: string) => (
    <EnvironmentsPanel
      projectId={projectId}
      projectName={projectId}
      services={services}
      databases={databases}
      keyValues={keyValues}
      servicePending={null}
      onRunServiceAction={vi.fn()}
    />
  );
  const router = createRouter({
    routeTree: createRootRoute({
      component: () => (
        <>
          <Overview />
          {overviewOnly ? null : panel("shop")}
          {overviewOnly ? null : panel("tools")}
        </>
      ),
    }),
    history: createMemoryHistory({ initialEntries: ["/"] }),
  });
  render(
    <ApolloProvider client={client}>
      <RouterProvider router={router} />
    </ApolloProvider>,
  );
  if (!overviewOnly) {
    await screen.findByRole("region", { name: "staging" });
    await screen.findByRole("region", { name: "ops" });
  }
  await waitFor(() => expect(rows("Overview")).toHaveLength(3));
}

// Radix can leave its modal `pointer-events: none` on jsdom's body after a
// menu closes; in a browser closing restores it.
const setupUser = () => userEvent.setup({ pointerEventsCheck: 0 });
type User = ReturnType<typeof setupUser>;

/** The names listed in a section, by its accessible name. */
const rows = (name: string) =>
  [
    ...screen
      .getByRole("region", { name, hidden: true })
      .querySelectorAll("[data-row]"),
  ].map((row) => row.textContent);

/** Every project member in none of that project's environments. */
const projectOnly = () =>
  Object.entries(server.projects).flatMap(([projectId, members]) =>
    (["serviceIds", "databaseIds", "keyValueIds"] as const).flatMap((field) =>
      members[field].filter(
        (id) =>
          !Object.values(server.environments).some(
            (environment) =>
              environment.projectId === projectId &&
              environment[field].includes(id),
          ),
      ),
    ),
  );

/**
 * Opens a row's menu in `where`, opens the `OverflowMove` panel, navigates
 * `path` (`["Move", project, environment]` or `["Move", workspace]`), and
 * clicks `Move service`.
 */
async function moveRow(user: User, where: string, id: string, path: string[]) {
  const panel = await openMovePanel(user, where, id);
  for (const name of path.slice(1)) {
    await user.click(within(panel).getByRole("button", { name }));
  }
  await user.click(within(panel).getByRole("button", { name: "Move service" }));
}

/** Opens a row's menu in `where` and its `OverflowMove` panel. */
async function openMovePanel(user: User, where: string, id: string) {
  const region = screen.getByRole("region", { name: where });
  await user.click(
    within(region).getByRole("button", { name: `Actions for ${id}` }),
  );
  const trigger = await screen.findByRole("menuitem", { name: "Move" });
  trigger.focus();
  await user.keyboard("{ArrowRight}");
  await waitFor(() =>
    expect(
      document.querySelector('[data-slot="overflow-move-panel"]'),
    ).not.toBeNull(),
  );
  return document.querySelector<HTMLElement>(
    '[data-slot="overflow-move-panel"]',
  )!;
}

/** A row's Actions button in `where`. */
const actionsButton = (where: string, id: string) =>
  within(screen.getByRole("region", { name: where })).getByRole("button", {
    name: `Actions for ${id}`,
  });

/** Presses a key, and waits for the focus to be on the control named. */
async function pressTo(
  user: User,
  keys: string,
  role: string,
  name: string | RegExp,
) {
  await user.keyboard(keys);
  await waitFor(() => expect(screen.getByRole(role, { name })).toHaveFocus());
}

/** Opens a row's Move panel by keyboard, from its Actions button on. */
async function openByKeyboard(user: User, where: string, id: string) {
  act(() => actionsButton(where, id).focus());
  await pressTo(user, "{Enter}", "menuitem", "Metrics");
  await pressTo(user, "{ArrowDown}", "menuitem", "Settings");
  await pressTo(user, "{ArrowDown}", "menuitem", "Move");
  await user.keyboard("{Enter}");
  return screen.findByRole("dialog", { name: "Move" });
}

/** The text of a success toast, which holds links. */
function successText(index = 0) {
  const router = createRouter({
    routeTree: createRootRoute({
      component: () => toast.success.mock.calls[index][0] as ReactNode,
    }),
    history: createMemoryHistory({ initialEntries: ["/"] }),
  });
  return render(<RouterProvider router={router} />).container;
}

const FIELD = {
  service: "serviceIds",
  database: "databaseIds",
  keyvalue: "keyValueIds",
} as const;

describe("a row's Move into another project's environment", () => {
  it.each([
    { kind: "service", id: "api" },
    { kind: "database", id: "shop-db" },
    { kind: "keyvalue", id: "shop-kv" },
  ] as const)(
    "lands a $kind from a project's section in that environment's section",
    async ({ kind, id }) => {
      const user = setupUser();
      await renderPages();
      await moveRow(user, "staging", id, ["Move", "tools", "ops"]);

      await waitFor(() => expect(rows("ops")).toContain(id));
      expect(rows("staging")).not.toContain(id);
      expect(rows("Overview")).not.toContain(id);
      expect(server.environments.ops[FIELD[kind]]).toContain(id);
      expect(server.projects.tools[FIELD[kind]]).toContain(id);
      expect(server.projects.shop[FIELD[kind]]).not.toContain(id);
      // Through the environment's write, never a project's.
      expect(server.writes().map(([op]) => op)).toEqual([
        `SetEnvironment${{ service: "Services", database: "Databases", keyvalue: "KeyValues" }[kind]}`,
      ]);
      expect(projectOnly()).toEqual([]);
      await waitFor(() => expect(toast.success).toHaveBeenCalledOnce());
      const said = successText();
      await waitFor(() =>
        expect(said).toHaveTextContent(
          `Moved ${id} into the ops environment of tools.`,
        ),
      );
      expect(toast.error).not.toHaveBeenCalled();
    },
  );

  it.each([
    { kind: "service", id: "loose" },
    { kind: "database", id: "loose-db" },
    { kind: "keyvalue", id: "loose-kv" },
  ] as const)(
    "lands an ungrouped $kind from the Overview in that environment's section",
    async ({ kind, id }) => {
      const user = setupUser();
      await renderPages();
      // In no project, so the workspace is not offered.
      const panel = await openMovePanel(user, "Overview", id);
      await within(panel).findByRole("button", { name: "tools" });
      expect(within(panel).queryByRole("button", { name: "Test" })).toBeNull();
      await user.click(within(panel).getByRole("button", { name: "Close" }));

      await moveRow(user, "Overview", id, ["Move", "shop", "production"]);

      await waitFor(() => expect(rows("production")).toContain(id));
      await waitFor(() => expect(rows("Overview")).not.toContain(id));
      expect(server.environments.production[FIELD[kind]]).toContain(id);
      expect(server.projects.shop[FIELD[kind]]).toContain(id);
      expect(
        server
          .writes()
          .every(([op]) => String(op).startsWith("SetEnvironment")),
      ).toBe(true);
      expect(projectOnly()).toEqual([]);
      await waitFor(() => expect(toast.success).toHaveBeenCalledOnce());
    },
  );

  it("moves a row between its own project's environments", async () => {
    const user = setupUser();
    await renderPages();
    await moveRow(user, "production", "web", ["Move", "shop", "staging"]);
    await waitFor(() => expect(rows("staging")).toContain("web"));
    expect(rows("production")).not.toContain("web");
    expect(server.projects.shop.serviceIds).toContain("web");
    expect(projectOnly()).toEqual([]);
  });

  it("ungroups a row from the workspace item", async () => {
    const user = setupUser();
    await renderPages();
    await moveRow(user, "staging", "shop-db", ["Move", "Test"]);

    await waitFor(() => expect(rows("Overview")).toContain("shop-db"));
    expect(rows("staging")).not.toContain("shop-db");
    for (const members of Object.values(server.projects)) {
      expect(members.databaseIds).not.toContain("shop-db");
    }
    expect(projectOnly()).toEqual([]);
    await waitFor(() => expect(toast.success).toHaveBeenCalledOnce());
    const said = successText();
    await waitFor(() =>
      expect(said).toHaveTextContent("Moved shop-db out of shop."),
    );
  });
});

describe("a row's Move that does not go through", () => {
  it("shows the refusal's reason and keeps the row where it was", async () => {
    server.intercept = (op) =>
      op === "SetEnvironmentServices"
        ? {
            error: codedGraphQLError(
              "ENVIRONMENT_BUSY",
              {},
              "environment ops is being deleted",
            ),
          }
        : undefined;
    const user = setupUser();
    await renderPages();
    await moveRow(user, "staging", "api", ["Move", "tools", "ops"]);

    await waitFor(() =>
      expect(toast.error).toHaveBeenCalledExactlyOnceWith(
        "Environment ops is being deleted",
      ),
    );
    expect(toast.success).not.toHaveBeenCalled();
    expect(rows("staging")).toContain("api");
    expect(rows("ops")).not.toContain("api");
    expect(server.environments.staging.serviceIds).toContain("api");
  });

  it("keeps a protected environment disabled with its reason for a non-Admin", async () => {
    vi.mocked(useCapabilities).mockReturnValue(
      mockCapabilities({ role: "DEVELOPER", canManage: false }),
    );
    const user = setupUser();
    await renderPages();
    const panel = await openMovePanel(user, "staging", "api");
    await user.click(within(panel).getByRole("button", { name: "tools" }));
    const vault = within(panel).getByRole("button", { name: /vault/ });
    expect(vault).toHaveAttribute("aria-disabled", "true");
    vault.focus();
    expect(await screen.findByRole("tooltip")).toHaveTextContent(
      "Only an admin can create resources in a protected environment or move them into or out of it.",
    );
    await user.click(vault);
    expect(
      within(panel).getByRole("button", { name: "Move service" }),
    ).toBeDisabled();
    expect(server.writes()).toEqual([]);
    expect(rows("staging")).toContain("api");
  });

  it("asks nothing first, and says in Render's words why an env group's link keeps it (w1/191)", async () => {
    server.intercept = (op) =>
      op === "SetEnvironmentServices"
        ? {
            error: codedGraphQLError("SERVICE_MOVE_LINKED_ENV_GROUPS", {
              serviceIds: ["api"],
              envGroupIds: ["secrets"],
            }),
          }
        : undefined;
    const user = setupUser();
    await renderPages();
    await moveRow(user, "staging", "api", ["Move", "tools", "ops"]);

    await waitFor(() =>
      expect(toast.error).toHaveBeenCalledExactlyOnceWith(
        "Cannot move service with linked environment groups. Consider creating a new service instead.",
      ),
    );
    expect(screen.queryByRole("alertdialog")).toBeNull();
    expect(toast.success).not.toHaveBeenCalled();
    expect(rows("staging")).toContain("api");
    expect(server.environments.staging.serviceIds).toContain("api");
  });
});

describe("a row's Move by keyboard (w3-routine/352)", () => {
  it.each([
    { kind: "service", id: "api" },
    { kind: "database", id: "shop-db" },
    { kind: "keyvalue", id: "shop-kv" },
  ] as const)(
    "moves a $kind from its row's menu, and lands on its button in its new place",
    async ({ kind, id }) => {
      const user = setupUser();
      await renderPages();
      await openByKeyboard(user, "staging", id);

      await waitFor(() =>
        expect(screen.getByRole("button", { name: "Test" })).toHaveFocus(),
      );
      await pressTo(user, "{ArrowDown}", "button", "Create new project");
      await pressTo(user, "{ArrowDown}", "button", "shop");
      await pressTo(user, "{ArrowDown}", "button", "tools");
      // Its environments open on the way back, a row of the same name.
      await pressTo(user, "{Enter}", "button", "tools");
      await pressTo(user, "{ArrowDown}", "link", "Upgrade");
      await pressTo(user, "{ArrowDown}", "button", "ops");
      await user.keyboard("{Enter}");
      expect(screen.getByRole("button", { name: "ops" })).toHaveAttribute(
        "aria-pressed",
        "true",
      );
      expect(server.writes()).toEqual([]);
      await pressTo(user, "{End}", "button", "Move service");
      await user.keyboard("{Enter}");

      await waitFor(() => expect(rows("staging")).not.toContain(id));
      expect(server.environments.ops[FIELD[kind]]).toContain(id);
      await waitFor(() => expect(actionsButton("ops", id)).toHaveFocus());
    },
  );

  it("goes back by its row and by Left, and Escape closes it all", async () => {
    const user = setupUser();
    await renderPages();
    const panel = await openByKeyboard(user, "staging", "api");
    const button = (name: string) =>
      within(panel).getByRole("button", { name });

    // Tab goes around, over Move service while it is off.
    await waitFor(() => expect(button("Test")).toHaveFocus());
    await pressTo(user, "{Shift>}{Tab}{/Shift}", "button", "Close");
    await pressTo(user, "{Tab}", "button", "Test");
    await pressTo(user, "{ArrowUp}", "button", "Test");

    act(() => button("shop").focus());
    await user.keyboard("{Enter}");
    expect(within(panel).getByText("Environments")).toBeInTheDocument();
    expect(button("shop")).toHaveFocus();
    await pressTo(user, "{Enter}", "button", "Test");
    expect(within(panel).getByText("Projects")).toBeInTheDocument();

    act(() => button("shop").focus());
    await user.keyboard("{Enter}");
    // From any of its controls, a chosen environment included.
    act(() => button("production").focus());
    await user.keyboard("{Enter}");
    await pressTo(user, "{End}", "button", "Move service");
    await pressTo(user, "{ArrowLeft}", "button", "Test");
    expect(within(panel).getByText("Projects")).toBeInTheDocument();
    expect(button("Move service")).toBeDisabled();

    // From the projects, Left closes the panel, as it does a submenu.
    await pressTo(user, "{ArrowLeft}", "menuitem", "Move");
    expect(screen.queryByRole("dialog")).toBeNull();
    await user.keyboard("{ArrowRight}");
    await waitFor(() =>
      expect(screen.getByRole("button", { name: "Test" })).toHaveFocus(),
    );
    await user.keyboard("{Escape}");
    await waitFor(() => expect(actionsButton("staging", "api")).toHaveFocus());
    expect(screen.queryByRole("menu")).toBeNull();
    expect(server.writes()).toEqual([]);
  });

  it("reaches an environment that is off, and reads why", async () => {
    vi.mocked(useCapabilities).mockReturnValue(
      mockCapabilities({ role: "DEVELOPER", canManage: false }),
    );
    const user = setupUser();
    await renderPages();
    const panel = await openByKeyboard(user, "staging", "api");
    act(() => within(panel).getByRole("button", { name: "tools" }).focus());
    await user.keyboard("{Enter}");
    await pressTo(user, "{End}{ArrowUp}", "button", /vault/);
    expect(await screen.findByRole("tooltip")).toHaveTextContent(
      "Only an admin can create resources in a protected environment or move them into or out of it.",
    );
    await user.keyboard("{Enter}");
    expect(
      within(panel).getByRole("button", { name: "Move service" }),
    ).toBeDisabled();
    expect(server.writes()).toEqual([]);
  });

  /** Chooses where a row goes, and presses Move service. */
  async function moveByKeyboard(user: User, where: string, path: string[]) {
    const [id, project, environment] = path;
    const panel = await openByKeyboard(user, where, id);
    for (const name of [project, environment]) {
      act(() => within(panel).getByRole("button", { name }).focus());
      await user.keyboard("{Enter}");
    }
    await pressTo(user, "{End}", "button", "Move service");
    await user.keyboard("{Enter}");
  }

  it("waits for the projects, then goes to the first row", async () => {
    server.hold.add("EnvGroupScopeIndex");
    const user = setupUser();
    await renderPages({ overviewOnly: true });
    const panel = await openByKeyboard(user, "Overview", "loose");
    await waitFor(() => expect(panel).toHaveFocus());
    expect(within(panel).getByRole("status")).toBeInTheDocument();
    server.release("EnvGroupScopeIndex");
    await waitFor(() =>
      expect(
        within(panel).getByRole("button", { name: "Create new project" }),
      ).toHaveFocus(),
    );
  });

  it("goes on to the control after a row that has left the page", async () => {
    const user = setupUser();
    await renderPages({ overviewOnly: true });
    await moveByKeyboard(user, "Overview", ["loose", "shop", "production"]);
    await waitFor(() => expect(rows("Overview")).not.toContain("loose"));
    await waitFor(() =>
      expect(actionsButton("Overview", "loose-db")).toHaveFocus(),
    );
  });

  it("comes back to the row's button when the move is refused", async () => {
    server.intercept = (op) =>
      op === "SetEnvironmentServices"
        ? { error: codedGraphQLError("ENVIRONMENT_BUSY", {}, "busy") }
        : undefined;
    const user = setupUser();
    await renderPages();
    await moveByKeyboard(user, "staging", ["api", "tools", "ops"]);
    await waitFor(() => expect(toast.error).toHaveBeenCalledOnce());
    await waitFor(() => expect(actionsButton("staging", "api")).toHaveFocus());
  });

  it("stays where the person has gone while the move ran", async () => {
    server.hold.add("SetEnvironmentServices");
    const user = setupUser();
    await renderPages();
    await moveByKeyboard(user, "staging", ["api", "tools", "ops"]);
    await waitFor(() =>
      expect(server.waiting("SetEnvironmentServices")).toBe(1),
    );
    const elsewhere = actionsButton("production", "web");
    act(() => elsewhere.focus());
    server.release("SetEnvironmentServices");
    await waitFor(() => expect(rows("staging")).not.toContain("api"));
    await waitFor(() => expect(toast.success).toHaveBeenCalledOnce());
    expect(elsewhere).toHaveFocus();
  });

  it("leaves the focus alone after a move by mouse", async () => {
    const user = setupUser();
    await renderPages();
    await moveRow(user, "staging", "api", ["Move", "tools", "ops"]);
    await waitFor(() => expect(rows("staging")).not.toContain("api"));
    await waitFor(() => expect(toast.success).toHaveBeenCalledOnce());
    expect(document.body).toHaveFocus();
  });
});
