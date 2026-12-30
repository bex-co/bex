import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { ApolloProvider } from "@apollo/client/react";
import {
  Outlet,
  RouterProvider,
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
} from "@tanstack/react-router";
import { beforeAll, describe, expect, it, vi } from "vitest";
import { a11yViolations } from "@/test/axe";
import { fakeBexApi, settle, type Answers } from "@/test/fake-bex-api";
import { DashboardBreadcrumbs } from "../dashboard-breadcrumbs";

// w3-routine/337: a service's, Postgres's or Key Value's crumb has its own
// type's icon and opens Render's "Switch Service" menu: the resources of its
// environment, or those in none and the sandbox groups, each with its type's
// icon, the newest change first and the open one checked and focused.
// w3-routine/342: a sandbox group's, webhook's and environment group's crumb
// opens Render's menu of its own kind, and the project and environment menus
// open on the current one too.

vi.mock("@/features/workspaces/context/hooks", async () =>
  (await import("@/test/mocks/workspace")).mockWorkspaceContext("tea-1"),
);

beforeAll(() => {
  if (!Element.prototype.hasPointerCapture) {
    Element.prototype.hasPointerCapture = () => false;
  }
});

const service = (id: string, type: string, at: string, more: Answers = {}) => ({
  __typename: "Service",
  id,
  name: `${type}-${id}`,
  type,
  updatedAt: at,
  ...more,
});

const SERVICES = [
  service("srv-1", "web_service", "2026-12-01T00:00:00Z"),
  service("srv-2", "private_service", "2026-12-02T00:00:00Z"),
  service("srv-3", "background_worker", "2026-12-03T00:00:00Z"),
  service("crn-4", "cron_job", "2026-12-04T00:00:00Z"),
  // A saved setting moves nothing: its last deploy orders it, last of all.
  service("srv-5", "static_site", "2026-12-30T00:00:00Z", {
    lastDeployedAt: "2026-11-01T00:00:00Z",
  }),
  service("srv-staging", "web_service", "2026-12-05T00:00:00Z"),
  service("srv-loose", "web_service", "2026-12-06T00:00:00Z"),
];

const PRODUCTION = {
  __typename: "Environment",
  id: "evm-production",
  name: "Production",
  projectId: "prj-1",
  serviceIds: ["srv-1", "srv-2", "srv-3", "crn-4", "srv-5"],
  databaseIds: ["dpg-1"],
  keyValueIds: ["red-1"],
};
const STAGING = {
  __typename: "Environment",
  id: "evm-staging",
  name: "Staging",
  projectId: "prj-1",
  serviceIds: ["srv-staging"],
};
const PROJECT = { __typename: "Project", id: "prj-1", name: "Core" };

type Given = Parameters<typeof fakeBexApi>[0];

function answers(): Given {
  return {
    Databases: {
      databases: [
        {
          __typename: "Database",
          id: "dpg-1",
          name: "orders",
          updatedAt: "2026-12-07T00:00:00Z",
        },
        {
          __typename: "Database",
          id: "dpg-loose",
          name: "scratch",
          updatedAt: "2026-12-08T00:00:00Z",
        },
      ],
    },
    KeyValues: {
      keyValues: [
        {
          __typename: "KeyValue",
          id: "red-1",
          name: "sessions",
          updatedAt: "2026-12-09T00:00:00Z",
        },
      ],
    },
    SandboxGroups: {
      sandboxGroups: [
        {
          __typename: "SandboxGroup",
          id: "sbg-1",
          name: "agents",
          updatedAt: "2026-12-01T00:00:00Z",
        },
        {
          __typename: "SandboxGroup",
          id: "sbg-placed",
          name: "placed",
          environmentId: "evm-production",
          updatedAt: "2026-11-30T00:00:00Z",
        },
      ],
    },
    Services: { services: SERVICES },
    Projects: { projects: [PROJECT] },
    Environments: { environments: [PRODUCTION, STAGING] },
    EnvGroupScopeIndex: {
      projects: [PROJECT],
      workspaceEnvironments: [PRODUCTION, STAGING],
    },
  };
}

const IN_PRODUCTION = {
  projectId: "prj-1",
  environmentId: "evm-production",
};

async function renderAt(
  pathname: string,
  given: Given,
  Breadcrumbs = DashboardBreadcrumbs,
) {
  const api = fakeBexApi(given);
  const root = createRootRoute({
    component: () => (
      <>
        <Breadcrumbs />
        <Outlet />
      </>
    ),
  });
  const routes = [
    "/services/$serviceId",
    "/static/$serviceId",
    "/databases/$databaseId",
    "/keyvalue/$keyValueId",
    "/sandbox-groups/$sandboxGroupId",
    "/env-groups/$groupId",
    "/webhook/$webhookId",
    "/project/$projectId",
    "/project/$projectId/environment/$environmentId",
  ].map((path) =>
    createRoute({ getParentRoute: () => root, path, component: () => null }),
  );
  const router = createRouter({
    routeTree: root.addChildren(routes),
    history: createMemoryHistory({ initialEntries: [pathname] }),
    context: {} as never,
  });
  render(
    <ApolloProvider client={api.client}>
      <RouterProvider router={router} />
    </ApolloProvider>,
  );
  await settle();
  return api;
}

/** An element's icons, by lucide's own names. */
const icons = (element: Element) =>
  [...element.querySelectorAll("svg")].map((icon) =>
    icon.classList[1].replace("lucide-", ""),
  );

/** The open menu's rows without the links at its foot: each one's name,
 *  icons and address. */
const rows = (links = 1) => {
  const items = within(screen.getByRole("menu")).getAllByRole("menuitem");
  return items
    .slice(0, items.length - links)
    .map((row) => [row.textContent, icons(row), row.getAttribute("href")]);
};

const crumb = (name: string) => screen.findByRole("button", { name });

describe("the resource crumb's icon and Switch service menu (w3-routine/337)", () => {
  it.each([
    ["web_service", "globe"],
    ["private_service", "lock"],
    ["background_worker", "cog"],
    ["cron_job", "clock"],
    ["static_site", "file-code"],
  ])("gives a %s its own icon", async (type, icon) => {
    await renderAt("/services/srv-1", {
      Server: { server: service("srv-1", type, "2026-12-01T00:00:00Z") },
    });
    expect(icons(await crumb(`${type}-srv-1`))).toEqual([icon, "chevron-down"]);
  });

  it("lists a cron job's environment, each row with its type's icon and page", async () => {
    const user = userEvent.setup();
    await renderAt("/services/crn-4", {
      ...answers(),
      Server: { server: { ...SERVICES[3], ...IN_PRODUCTION } },
    });
    await user.click(await crumb("cron_job-crn-4"));

    await screen.findByRole("menuitem", { name: "orders" });
    expect(rows()).toEqual([
      ["sessions", ["key-round"], "/keyvalue/red-1"],
      ["orders", ["database"], "/databases/dpg-1"],
      ["cron_job-crn-4", ["clock", "check"], "/services/crn-4"],
      ["background_worker-srv-3", ["cog"], "/services/srv-3"],
      ["private_service-srv-2", ["lock"], "/services/srv-2"],
      ["web_service-srv-1", ["globe"], "/services/srv-1"],
      ["static_site-srv-5", ["file-code"], "/static/srv-5"],
    ]);
    expect(await a11yViolations(screen.getByRole("menu"))).toEqual([]);
  });

  it("lists what is in no environment and every sandbox group for a service in none", async () => {
    const user = userEvent.setup();
    await renderAt("/services/srv-loose", {
      ...answers(),
      Server: { server: SERVICES[6] },
    });
    await user.click(await crumb("web_service-srv-loose"));

    await screen.findByRole("menuitem", { name: "scratch" });
    expect(rows()).toEqual([
      ["scratch", ["database"], "/databases/dpg-loose"],
      ["web_service-srv-loose", ["globe", "check"], "/services/srv-loose"],
      ["agents", ["boxes"], "/sandbox-groups/sbg-1"],
      ["placed", ["boxes"], "/sandbox-groups/sbg-placed"],
    ]);
  });

  it("opens on the current service, and the arrow keys start from it", async () => {
    const user = userEvent.setup();
    const scrolled = vi.spyOn(Element.prototype, "scrollIntoView");
    await renderAt("/services/crn-4", {
      ...answers(),
      Server: { server: { ...SERVICES[3], ...IN_PRODUCTION } },
    });
    (await crumb("cron_job-crn-4")).focus();
    await user.keyboard("{Enter}");

    const current = await screen.findByRole("menuitem", {
      name: "cron_job-crn-4",
    });
    expect(current).toHaveAttribute("aria-current", "page");
    await waitFor(() => expect(scrolled.mock.contexts).toEqual([current]));
    expect(current).toHaveFocus();
    expect(
      screen
        .getAllByRole("menuitem")
        .filter((row) => row.hasAttribute("aria-current")),
    ).toEqual([current]);

    await user.keyboard("{ArrowDown}");
    expect(
      screen.getByRole("menuitem", { name: "background_worker-srv-3" }),
    ).toHaveFocus();
  });

  it.each([
    ["/databases/dpg-1", "dpg-1", "orders", "database"],
    ["/keyvalue/red-1", "red-1", "sessions", "key-round"],
  ])("opens the same menu from %s", async (path, id, name, icon) => {
    const user = userEvent.setup();
    await renderAt(path, {
      ...answers(),
      Database: {
        database: { __typename: "Database", id, name, ...IN_PRODUCTION },
      },
      KeyValue: {
        keyValue: { __typename: "KeyValue", id, name, ...IN_PRODUCTION },
      },
    });
    const button = await crumb(name);
    expect(icons(button)).toEqual([icon, "chevron-down"]);
    await user.click(button);

    const current = await screen.findByRole("menuitem", { name });
    expect(current).toHaveAttribute("aria-current", "page");
    expect(icons(current)).toEqual([icon, "check"]);
    expect(rows()).toHaveLength(7);
  });

  it("keeps the open resource in its menu when the lists do not hold it", async () => {
    const user = userEvent.setup();
    await renderAt("/services/srv-new", {
      ...answers(),
      Server: {
        server: {
          ...service("srv-new", "cron_job", "2026-12-31T00:00:00Z"),
          ...IN_PRODUCTION,
        },
      },
    });
    await user.click(await crumb("cron_job-srv-new"));

    await screen.findByRole("menuitem", { name: "orders" });
    expect(rows()[0]).toEqual([
      "cron_job-srv-new",
      ["clock", "check"],
      "/services/srv-new",
    ]);
    expect(rows()).toHaveLength(8);
  });

  it("says a list failed beside the ones that answered, and reads it again when reopened", async () => {
    const user = userEvent.setup();
    const given: Given = {
      ...answers(),
      Databases: "fail",
      // Not theirs to read: an answer, not a failure.
      KeyValues: "refuse",
      Server: { server: { ...SERVICES[3], ...IN_PRODUCTION } },
    };
    await renderAt("/services/crn-4", given);
    await user.click(await crumb("cron_job-crn-4"));

    const failed = "Couldn't load some resources. Close and reopen to retry.";
    await screen.findByRole("menuitem", { name: failed });
    expect(
      screen.getByRole("menuitem", { name: "web_service-srv-1" }),
    ).toBeInTheDocument();

    given.Databases = answers().Databases;
    await user.keyboard("{Escape}");
    await waitFor(() => expect(screen.queryByRole("menu")).toBeNull());
    await user.click(await crumb("cron_job-crn-4"));
    expect(
      await screen.findByRole("menuitem", { name: "orders" }),
    ).toBeInTheDocument();
    expect(screen.queryByText(failed)).not.toBeInTheDocument();
  });

  // The menu is a chunk of its own: one that went with an older deploy leaves
  // the page alone, and says so once the menu is opened.
  it("says its rows did not load, and loads them when reopened", async () => {
    const user = userEvent.setup();
    const chunk = vi.fn(() => {
      throw new TypeError("Failed to fetch dynamically imported module: x");
    });
    vi.resetModules();
    vi.doMock("../switcher-rows", chunk);
    try {
      const breadcrumbs = await import("../dashboard-breadcrumbs");
      await renderAt(
        "/services/crn-4",
        {
          ...answers(),
          Server: { server: { ...SERVICES[3], ...IN_PRODUCTION } },
        },
        breadcrumbs.DashboardBreadcrumbs,
      );
      const button = await crumb("cron_job-crn-4");
      await user.hover(button);
      await waitFor(() => expect(chunk).toHaveBeenCalled());
      await user.click(button);
      expect(
        await screen.findByRole("menuitem", {
          name: "Couldn't load some resources. Close and reopen to retry.",
        }),
      ).toBeInTheDocument();
      expect(
        screen.getByRole("menuitem", { name: "All resources" }),
      ).toHaveAttribute("href", "/");

      vi.doUnmock("../switcher-rows");
      await user.keyboard("{Escape}");
      await waitFor(() => expect(screen.queryByRole("menu")).toBeNull());
      await user.click(button);
      expect(
        await screen.findByRole("menuitem", { name: "orders" }),
      ).toBeInTheDocument();
    } finally {
      vi.doUnmock("../switcher-rows");
      vi.resetModules();
    }
  });
});

/** The one row the open menu marks as current, which has the focus. */
async function expectOpenOn(name: string) {
  const current = await screen.findByRole("menuitem", { name });
  expect(current).toHaveAttribute("aria-current", "page");
  expect(current).toHaveFocus();
  expect(
    screen
      .getAllByRole("menuitem")
      .filter((row) => row.hasAttribute("aria-current")),
  ).toEqual([current]);
}

const envGroup = (id: string, day: string, environmentId?: string) => ({
  __typename: "EnvGroup",
  id: `evg-${id}`,
  name: id,
  environmentId,
  updatedAt: `2026-12-${day}T00:00:00Z`,
});
const ENV_GROUPS = [
  envGroup("shared", "01"),
  envGroup("payments", "02", "evm-production"),
  envGroup("search", "04", "evm-production"),
  envGroup("staging", "03", "evm-staging"),
];

const webhook = (id: string, day: string, name = id) => ({
  __typename: "WebhookEndpoint",
  id: `whk-${id}`,
  name,
  url: `https://hooks.example.com/${id}`,
  createdAt: `2026-12-${day}T00:00:00Z`,
});
const WEBHOOKS = [
  webhook("oldest", "01"),
  webhook("newest", "03"),
  webhook("unnamed", "02", " "),
];

describe("the other crumbs' menus (w3-routine/342)", () => {
  it.each([
    ["in no environment", "sbg-1", "agents", []],
    [
      "in an environment",
      "sbg-placed",
      "placed",
      [
        ["Core", "folder-kanban"],
        ["Production", "boxes"],
      ],
    ],
  ])(
    "lists every sandbox group and what is in no environment from a group %s",
    async (_, id, name, before) => {
      const user = userEvent.setup();
      const given = answers();
      const api = await renderAt(`/sandbox-groups/${id}`, {
        ...given,
        SandboxGroup: {
          sandboxGroup: (
            given.SandboxGroups as { sandboxGroups: { id: string }[] }
          ).sandboxGroups.find((group) => group.id === id),
        },
      });
      const nav = screen.getByRole("navigation", { name: "Breadcrumbs" });
      expect(
        within(nav)
          .getAllByRole("button")
          .map((button) => [button.textContent, icons(button)[0]]),
      ).toEqual([...before, [name, "boxes"]]);
      expect(api.names()).not.toContain("SandboxGroups");

      await user.click(await crumb(name));
      await expectOpenOn(name);
      expect(screen.getByText("Switch sandbox group")).toBeInTheDocument();
      const marked = (row: string) => (row === name ? ["check"] : []);
      expect(rows(0)).toEqual([
        ["scratch", ["database"], "/databases/dpg-loose"],
        ["web_service-srv-loose", ["globe"], "/services/srv-loose"],
        ["agents", ["boxes", ...marked("agents")], "/sandbox-groups/sbg-1"],
        [
          "placed",
          ["boxes", ...marked("placed")],
          "/sandbox-groups/sbg-placed",
        ],
      ]);
      expect(await a11yViolations(screen.getByRole("menu"))).toEqual([]);
    },
  );

  it.each([
    [
      "an environment's",
      ENV_GROUPS[1],
      ["layers", "chevron-down"],
      ["search", "payments"],
    ],
    [
      "the workspace's",
      ENV_GROUPS[0],
      ["chevron-down"],
      ["search", "staging", "payments", "shared"],
    ],
  ])(
    "lists %s environment groups, the last changed first",
    async (_, group, icon, names) => {
      const user = userEvent.setup();
      const api = await renderAt(`/env-groups/${group.id}`, {
        ...answers(),
        EnvGroup: { envGroup: group },
        EnvGroups: { envGroups: ENV_GROUPS },
      });
      const button = await crumb(group.name);
      expect(icons(button)).toEqual(icon);
      expect(api.names()).not.toContain("EnvGroups");

      await user.click(button);
      await expectOpenOn(group.name);
      expect(screen.getByText("Switch environment groups")).toBeInTheDocument();
      expect(rows(0)).toEqual(
        names.map((name) => [
          name,
          name === group.name ? ["layers", "check"] : ["layers"],
          `/env-groups/evg-${name}`,
        ]),
      );
    },
  );

  it("lists the workspace's webhooks, the last created first", async () => {
    const user = userEvent.setup();
    const api = await renderAt("/webhook/whk-oldest", {
      WebhookEndpoint: { webhookEndpoint: WEBHOOKS[0] },
      WebhookEndpoints: { webhookEndpoints: WEBHOOKS },
    });
    const button = await crumb("oldest");
    expect(icons(button)).toEqual(["chevron-down"]);
    expect(api.names()).toEqual(["WebhookEndpoint"]);

    await user.click(button);
    await expectOpenOn("oldest");
    expect(screen.getByText("Switch webhook")).toBeInTheDocument();
    expect(rows(0)).toEqual([
      ["newest", ["webhook"], "/webhook/whk-newest"],
      [
        "https://hooks.example.com/unnamed",
        ["webhook"],
        "/webhook/whk-unnamed",
      ],
      ["oldest", ["webhook", "check"], "/webhook/whk-oldest"],
    ]);
  });

  it("keeps the open webhook and says so when the list fails", async () => {
    const user = userEvent.setup();
    await renderAt("/webhook/whk-oldest", {
      WebhookEndpoint: { webhookEndpoint: WEBHOOKS[0] },
      WebhookEndpoints: "fail",
    });
    await user.click(await crumb("oldest"));

    await expectOpenOn("oldest");
    expect(
      screen.getAllByRole("menuitem").map((row) => row.textContent),
    ).toEqual([
      "oldest",
      "Couldn't load some resources. Close and reopen to retry.",
    ]);
  });

  it("opens the project menu on the current one, by name", async () => {
    const user = userEvent.setup();
    const project = (id: string, name: string) => ({ ...PROJECT, id, name });
    await renderAt("/project/prj-1", {
      ...answers(),
      Projects: {
        projects: [
          project("prj-2", "Website"),
          PROJECT,
          project("prj-3", "analytics"),
        ],
      },
    });
    await user.click(await crumb("Core"));

    await expectOpenOn("Core");
    expect(rows(2)).toEqual([
      ["analytics", ["folder-kanban"], "/project/prj-3"],
      ["Core", ["folder-kanban", "check"], "/project/prj-1"],
      ["Website", ["folder-kanban"], "/project/prj-2"],
    ]);
  });

  it("opens the environment menu on the current one, whose crumb shows that it is protected", async () => {
    const user = userEvent.setup();
    const environments = [
      { ...PRODUCTION, protectedStatus: "unprotected" },
      { ...STAGING, protectedStatus: "protected" },
    ];
    await renderAt("/services/srv-staging", {
      ...answers(),
      Environments: { environments },
      Server: {
        server: {
          ...SERVICES[5],
          projectId: "prj-1",
          environmentId: "evm-staging",
        },
      },
    });
    const button = await crumb("Staging");
    expect(icons(button)).toEqual(["lock-keyhole", "chevron-down"]);
    await user.click(button);

    await expectOpenOn("Staging");
    expect(rows(0)).toEqual([
      ["Production", ["boxes"], "/project/prj-1/environment/evm-production"],
      ["Staging", ["boxes", "check"], "/project/prj-1/environment/evm-staging"],
    ]);
  });
});
