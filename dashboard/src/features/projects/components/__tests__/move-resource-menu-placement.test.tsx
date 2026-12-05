import { beforeAll, beforeEach, describe, expect, it, vi } from "vitest";
import { render, screen, waitFor, within } from "@testing-library/react";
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

async function renderPages() {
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
          {panel("shop")}
          {panel("tools")}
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
  await screen.findByRole("region", { name: "staging" });
  await screen.findByRole("region", { name: "ops" });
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
 * Opens a row's menu in `where` and walks `path`. jsdom's zero-size rects
 * defeat Radix's pointer-intent grace area, so the submenus are driven by
 * keyboard: ArrowRight opens one, Enter chooses the focused item.
 */
async function moveRow(user: User, where: string, id: string, path: string[]) {
  await openRowMenu(user, where, id, path.slice(0, -1));
  const item = await screen.findByRole("menuitem", { name: path.at(-1) });
  item.focus();
  await user.keyboard("{Enter}");
}

/** Opens a row's menu in `where` and the submenus `path` names. */
async function openRowMenu(
  user: User,
  where: string,
  id: string,
  path: string[],
) {
  const region = screen.getByRole("region", { name: where });
  await user.click(
    within(region).getByRole("button", { name: `Actions for ${id}` }),
  );
  for (const name of path) {
    const trigger = await screen.findByRole("menuitem", { name });
    trigger.focus();
    await user.keyboard("{ArrowRight}");
  }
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
      await openRowMenu(user, "Overview", id, ["Move"]);
      await screen.findByRole("menuitem", { name: "tools" });
      expect(screen.queryByRole("menuitem", { name: "Test" })).toBeNull();
      await user.keyboard("{Escape}{Escape}{Escape}");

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
    await openRowMenu(user, "staging", "api", ["Move", "tools"]);
    const vault = await screen.findByRole("menuitem", { name: "vault" });
    expect(vault).toHaveAttribute("aria-disabled", "true");
    vault.focus();
    expect(await screen.findByRole("tooltip")).toHaveTextContent(
      "Only an admin can create resources in a protected environment or move them into or out of it.",
    );
    await user.keyboard("{Enter}");
    expect(server.writes()).toEqual([]);
    expect(rows("staging")).toContain("api");
  });

  it("asks before it leaves a linked env group behind, and moves on Move anyway (w4/m238)", async () => {
    server.envGroups.secrets = {
      name: "secrets",
      environmentId: "staging",
      serviceLinks: ["api"],
    };
    server.environments.staging.envGroupIds.push("secrets");
    const user = setupUser();
    await renderPages();
    await moveRow(user, "staging", "api", ["Move", "tools", "ops"]);

    const dialog = await screen.findByRole("alertdialog", {
      name: "This move leaves linked groups behind",
    });
    expect(server.writes()).toEqual([]);
    await user.click(
      within(dialog).getByRole("button", { name: "Move anyway" }),
    );
    await waitFor(() => expect(rows("ops")).toContain("api"));
    expect(server.writes()).toEqual([
      ["SetEnvironmentServices", ["cron", "api"]],
    ]);
  });

  it("does not ask when the service moves to its linked group's environment", async () => {
    server.envGroups.secrets = {
      name: "secrets",
      environmentId: "ops",
      serviceLinks: ["api"],
    };
    server.environments.ops.envGroupIds.push("secrets");
    const user = setupUser();
    await renderPages();
    await moveRow(user, "staging", "api", ["Move", "tools", "ops"]);

    await waitFor(() => expect(rows("ops")).toContain("api"));
    expect(screen.queryByRole("alertdialog")).toBeNull();
  });
});
