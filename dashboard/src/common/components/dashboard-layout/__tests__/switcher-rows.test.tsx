import {
  act,
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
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
import { ScrollText } from "lucide-react";
import { beforeAll, describe, expect, it, vi } from "vitest";
import { a11yViolations } from "@/test/axe";
import { ENVIRONMENT_SETTINGS_ROUTE_ID } from "@/features/environments/lib/settings";
import { fakeBexApi, settle, type Answers } from "@/test/fake-bex-api";
import { SavedSearchType } from "@/graphql/definitions";
import { preloadContextualRailForMatches } from "../contextual-rails";
import { DashboardBreadcrumbs } from "../dashboard-breadcrumbs";
import { PageCrumb } from "../page-crumb";

// w3-routine/337: a service's, Postgres's or Key Value's crumb has its own
// type's icon and opens Render's "Switch Service" menu: the resources of its
// environment, or those in none and the sandbox groups, each with its type's
// icon, the newest change first and the open one checked and focused.
// w3-routine/342: a sandbox group's, webhook's and environment group's crumb
// opens Render's menu of its own kind, and the project and environment menus
// open on the current one too.
// w3-routine/346: the trail ends with the open page, whose crumb opens Render's
// "Switch page" menu: the resource's pages in the order of its sidebar or tabs.
// w3-routine/349: so do an organization's pages.
// w3-routine/347: a crumb's name is a link to its page, or on that page plain
// text, and the arrow after it is the button that opens its menu.
// w3-routine/348: the trail starts with an icon that leads to the workspace's
// Projects, or to the entry of its navigation the page is under.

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
    // As the app's root route does, so the trail is whole when it is drawn.
    beforeLoad: ({ location, matches }) =>
      preloadContextualRailForMatches(location.pathname, matches),
    component: () => (
      <>
        <Breadcrumbs />
        <Outlet />
      </>
    ),
  });
  const resources = [
    "/services/$serviceId",
    "/static/$serviceId",
    "/databases/$databaseId",
    "/keyvalue/$keyValueId",
    "/sandbox-groups/$sandboxGroupId",
    "/env-groups/$groupId",
    "/build-sources/$buildSourceId",
    "/blueprints/$blueprintId",
    "/webhook/$webhookId",
    "/project/$projectId",
    "/project/$projectId/environment/$environmentId",
    "/org/$orgId",
  ];
  const routes = [
    ...resources,
    ...resources.map((path) => `${path}/$page`),
    "/services/$serviceId/deploys/$deployId",
    "/services/$serviceId/deploys/$deployId/rollback",
    "/new",
    "/web/new",
    "/settings",
    "/project/$projectId/environment/$environmentId/web/new",
    "/project/$projectId/environment/$environmentId/new/env-group",
    "/project/$projectId/observability/logs/$type",
    "/blueprints/$blueprintId/sync/$syncId",
    "/build-sources/$buildSourceId/builds/$buildId",
    ENVIRONMENT_SETTINGS_ROUTE_ID,
  ].map((path) =>
    createRoute({ getParentRoute: () => root, path, component: () => null }),
  );
  const router = createRouter({
    routeTree: root.addChildren(routes),
    history: createMemoryHistory({ initialEntries: [pathname] }),
    context: {} as never,
  });
  await router.load();
  render(
    <ApolloProvider client={api.client}>
      <RouterProvider router={router} />
    </ApolloProvider>,
  );
  await settle();
  return { ...api, router };
}

/** An element's icons, by lucide's own names. */
const icons = (element: Element) =>
  [...element.querySelectorAll("svg")].map((icon) =>
    icon.classList[1].replace("lucide-", ""),
  );

/** The trail's crumbs in order: each is a link, a name, or what holds one of
 *  them and its menu's arrow. */
const crumbs = () =>
  [...screen.getByRole("navigation", { name: "Breadcrumbs" }).children].filter(
    (child) => child.matches("a, span"),
  );

/** The trail's crumbs in order, each one's name and first icon. */
const trail = () =>
  crumbs().map((child) => [child.textContent, icons(child)[0]]);

/** The open menu's rows without the links at its foot: each one's name,
 *  icons and address. */
const rows = (links = 1) => {
  const items = within(screen.getByRole("menu")).getAllByRole("menuitem");
  return items
    .slice(0, items.length - links)
    .map((row) => [row.textContent, icons(row), row.getAttribute("href")]);
};

const crumb = (name: string) =>
  waitFor(() => {
    const found = crumbs().find((child) => child.textContent === name);
    if (!found) throw new Error(`no crumb ${name} in ${trail()}`);
    return found as HTMLElement;
  });

/** The button that opens a crumb's menu. */
const arrow = async (name: string) =>
  within(await crumb(name)).getByRole("button");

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
    expect(icons(await crumb(`${type}-srv-1`))).toEqual([
      icon,
      "chevron-right",
    ]);
  });

  it("lists a cron job's environment, each row with its type's icon and page", async () => {
    const user = userEvent.setup();
    await renderAt("/services/crn-4", {
      ...answers(),
      Server: { server: { ...SERVICES[3], ...IN_PRODUCTION } },
    });
    await user.click(await arrow("cron_job-crn-4"));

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
    await user.click(await arrow("web_service-srv-loose"));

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
    (await arrow("cron_job-crn-4")).focus();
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
    expect(icons(await crumb(name))).toEqual([icon, "chevron-right"]);
    await user.click(await arrow(name));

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
    await user.click(await arrow("cron_job-srv-new"));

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
    await user.click(await arrow("cron_job-crn-4"));

    const failed = "Couldn't load some resources. Close and reopen to retry.";
    await screen.findByRole("menuitem", { name: failed });
    expect(
      screen.getByRole("menuitem", { name: "web_service-srv-1" }),
    ).toBeInTheDocument();

    given.Databases = answers().Databases;
    await user.keyboard("{Escape}");
    await waitFor(() => expect(screen.queryByRole("menu")).toBeNull());
    await user.click(await arrow("cron_job-crn-4"));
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
      await user.hover(screen.getByText("cron_job-crn-4"));
      await waitFor(() => expect(chunk).toHaveBeenCalled());
      const button = await arrow("cron_job-crn-4");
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
    ["in no environment", "sbg-1", "agents", [["Sandbox Groups", "box"]]],
    [
      "in an environment",
      "sbg-placed",
      "placed",
      [
        ["Projects", "folder-kanban"],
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
      expect(trail()).toEqual([
        ...before,
        [name, "boxes"],
        ["Sandboxes", "box"],
      ]);
      expect(api.names()).not.toContain("SandboxGroups");

      await user.click(await arrow(name));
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
      ["layers", "chevron-right"],
      ["search", "payments"],
    ],
    [
      "the workspace's",
      ENV_GROUPS[0],
      ["chevron-right"],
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
      expect(icons(await crumb(group.name))).toEqual(icon);
      expect(api.names()).not.toContain("EnvGroups");

      await user.click(await arrow(group.name));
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
    expect(icons(await crumb("oldest"))).toEqual(["chevron-right"]);
    expect(api.names()).toEqual(["WebhookEndpoint"]);

    await user.click(await arrow("oldest"));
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
    await user.click(await arrow("oldest"));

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
    await user.click(await arrow("Core"));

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
    expect(icons(await crumb("Staging"))).toEqual([
      "lock-keyhole",
      "chevron-right",
    ]);
    await user.click(await arrow("Staging"));

    await expectOpenOn("Staging");
    expect(rows(0)).toEqual([
      ["Production", ["boxes"], "/project/prj-1/environment/evm-production"],
      ["Staging", ["boxes", "check"], "/project/prj-1/environment/evm-staging"],
    ]);
  });
});

/** One kind's page: its trail's last crumb, and what its menu lists. */
interface PageCase {
  kind: string;
  path: string;
  given: Given;
  /** The open page's icon. */
  icon: string;
  open: string;
  /** Every page of the menu, in order: its name, icon and address. */
  pages: [string, string, string][];
}

const under = (
  base: string,
  pages: [name: string, icon: string, path: string][],
): PageCase["pages"] =>
  pages.map(([name, icon, path]) => [name, icon, base + path]);

const VIEWS = {
  SavedSearches: {
    savedSearches: [
      { id: "ssh-1", name: "App Logs", type: SavedSearchType.ApplicationLogs },
      { id: "ssh-2", name: "Traffic", type: SavedSearchType.RequestLogs },
      { id: "ssh-3", name: "Usage", type: SavedSearchType.Metrics },
    ].map((view) => ({ __typename: "SavedSearch", ...view })),
  },
};
const PROJECT_PAGES = under("/project/prj-1", [
  ["Overview", "folder-kanban", ""],
  [
    "App Logs",
    "scroll-text",
    "/observability/logs/application?savedSearchId=ssh-1",
  ],
  ["Traffic", "globe", "/observability/logs/request?savedSearchId=ssh-2"],
  [
    "Usage",
    "chart-no-axes-combined",
    "/observability/metrics?savedSearchId=ssh-3",
  ],
  ["Settings", "settings", "/settings"],
]);
const project = () => ({
  ...answers(),
  ...VIEWS,
  Project: { project: PROJECT },
});
const buildSource = (more: Answers) => ({
  BuildSource: {
    buildSource: {
      __typename: "BuildSource",
      id: "bds-1",
      name: "api",
      ...more,
    },
  },
});
const BUILDS: [string, string, string] = ["Builds", "package", ""];
const ORGANIZATION_PAGES = under("/org/org-1", [
  ["Workspaces", "layout-dashboard", "/workspaces"],
  ["Members", "users", "/members"],
  ["Settings", "settings", "/settings"],
]);

const CASES: PageCase[] = [
  {
    kind: "a web service",
    path: "/services/srv-1/env",
    given: { ...answers(), Server: { server: SERVICES[0] } },
    open: "Environment",
    icon: "braces",
    pages: under("/services/srv-1", [
      ["Deploys", "rocket", "/deploys"],
      ["Settings", "settings", "/settings"],
      ["Events", "activity", "/events"],
      ["Logs", "scroll-text", "/logs"],
      ["Metrics", "chart-no-axes-combined", "/metrics"],
      ["Compute", "cpu", "/compute"],
      ["Environment", "braces", "/env"],
      ["Shell", "square-terminal", "/shell"],
      ["Disk", "hard-drive", "/disk"],
      ["One-Off Jobs", "list-todo", "/jobs"],
    ]),
  },
  {
    kind: "a cron job",
    path: "/services/crn-4/runs",
    given: { ...answers(), Server: { server: SERVICES[3] } },
    open: "Runs",
    icon: "rotate-ccw-clock",
    pages: under("/services/crn-4", [
      ["Runs", "rotate-ccw-clock", "/runs"],
      ["Deploys", "rocket", "/deploys"],
      ["Settings", "settings", "/settings"],
      ["Events", "activity", "/events"],
      ["Logs", "scroll-text", "/logs"],
      ["Metrics", "chart-no-axes-combined", "/metrics"],
      ["Environment", "braces", "/env"],
      ["Shell", "square-terminal", "/shell"],
      ["One-Off Jobs", "list-todo", "/jobs"],
    ]),
  },
  {
    kind: "a static site",
    path: "/static/srv-5/headers",
    given: { ...answers(), Server: { server: SERVICES[4] } },
    open: "Headers",
    icon: "tags",
    pages: under("/static/srv-5", [
      ["Deploys", "rocket", "/deploys"],
      ["Settings", "settings", "/settings"],
      ["Events", "activity", "/events"],
      ["Metrics", "chart-no-axes-combined", "/metrics"],
      ["Environment", "braces", "/env"],
      ["Redirects/Rewrites", "arrow-right-left", "/redirects"],
      ["Headers", "tags", "/headers"],
    ]),
  },
  {
    kind: "a Postgres database",
    path: "/databases/dpg-1/recovery",
    given: {
      Database: {
        database: { __typename: "Database", id: "dpg-1", name: "orders" },
      },
    },
    open: "Recovery",
    icon: "rotate-ccw-clock",
    pages: under("/databases/dpg-1", [
      ["Info", "info", "/info"],
      ["Logs", "scroll-text", "/logs"],
      ["Metrics", "chart-no-axes-combined", "/metrics"],
      ["Plan", "sliders-horizontal", "/plan"],
      ["Apps", "app-window", "/apps"],
      ["Recovery", "rotate-ccw-clock", "/recovery"],
    ]),
  },
  {
    kind: "a Key Value instance",
    path: "/keyvalue/red-1",
    given: {
      KeyValue: {
        keyValue: { __typename: "KeyValue", id: "red-1", name: "sessions" },
      },
    },
    open: "Info",
    icon: "info",
    pages: under("/keyvalue/red-1", [
      ["Info", "info", "/info"],
      ["Logs", "scroll-text", "/logs"],
      ["Metrics", "chart-no-axes-combined", "/metrics"],
    ]),
  },
  {
    kind: "a project",
    path: "/project/prj-1",
    given: project(),
    open: "Overview",
    icon: "folder-kanban",
    pages: PROJECT_PAGES,
  },
  {
    kind: "a project's view",
    path: "/project/prj-1/observability/logs/request?savedSearchId=ssh-2",
    given: project(),
    open: "Traffic",
    icon: "globe",
    pages: PROJECT_PAGES,
  },
  {
    kind: "a project's settings",
    path: "/project/prj-1/settings",
    given: project(),
    open: "Settings",
    icon: "settings",
    pages: PROJECT_PAGES,
  },
  {
    // Render's trail reads Project › Environment › Overview there.
    kind: "an environment's settings",
    path: "/project/prj-1/environment/evm-staging/settings",
    given: project(),
    open: "Overview",
    icon: "folder-kanban",
    pages: PROJECT_PAGES,
  },
  {
    kind: "a Blueprint",
    path: "/blueprints/exs-1/sync/exe-1",
    given: {
      Blueprint: {
        blueprint: { __typename: "Blueprint", id: "exs-1", name: "platform" },
      },
    },
    open: "Syncs",
    icon: "refresh-ccw",
    pages: under("/blueprints/exs-1", [
      ["Resources", "boxes", "/resources"],
      ["Syncs", "refresh-ccw", "/syncs"],
      ["Settings", "settings", "/settings"],
    ]),
  },
  {
    kind: "a sandbox group",
    path: "/sandbox-groups/sbg-1/snapshots",
    given: {
      SandboxGroup: {
        sandboxGroup: { __typename: "SandboxGroup", id: "sbg-1", name: "ag" },
      },
    },
    open: "Snapshots",
    icon: "camera",
    pages: under("/sandbox-groups/sbg-1", [
      ["Sandboxes", "box", ""],
      ["Settings", "settings", "/settings"],
      ["Credentials", "key-round", "/credentials"],
      ["Snapshots", "camera", "/snapshots"],
      ["Images", "layers", "/images"],
    ]),
  },
  {
    kind: "a webhook",
    path: "/webhook/whk-oldest",
    given: { WebhookEndpoint: { webhookEndpoint: WEBHOOKS[0] } },
    open: "Activity",
    icon: "activity",
    pages: under("/webhook/whk-oldest", [
      ["Activity", "activity", "/activity"],
      ["Settings", "settings", "/settings"],
    ]),
  },
  {
    kind: "a build source made from a repository",
    path: "/build-sources/bds-1/builds/bld-1",
    given: buildSource({ git: { __typename: "GitBuildSource" } }),
    open: "Builds",
    icon: "package",
    pages: under("/build-sources/bds-1", [
      BUILDS,
      ["Services", "rocket", "/services"],
      ["Environment", "braces", "/environment"],
      ["Settings", "settings", "/settings"],
    ]),
  },
  {
    kind: "a build source made from an image",
    path: "/build-sources/bds-1/services",
    given: buildSource({}),
    open: "Services",
    icon: "rocket",
    pages: under("/build-sources/bds-1", [
      BUILDS,
      ["Services", "rocket", "/services"],
      ["Settings", "settings", "/settings"],
    ]),
  },
  ...ORGANIZATION_PAGES.map(([open, icon, path]) => ({
    kind: `an organization's ${open}`,
    path,
    given: {},
    open,
    icon,
    pages: ORGANIZATION_PAGES,
  })),
];

describe("the open page's crumb and Switch page menu (w3-routine/346)", () => {
  it.each(CASES)(
    "ends the trail of $kind with the open page and its pages' menu",
    async ({ path, given, open, icon, pages }) => {
      const user = userEvent.setup();
      await renderAt(path, given);
      expect(trail().at(-1)).toEqual([open, icon]);

      await user.click(await arrow(open));
      await expectOpenOn(open);
      expect(screen.getByText("Switch page")).toBeInTheDocument();
      expect(rows(0)).toEqual(
        pages.map(([name, pageIcon, href]) => [
          name,
          name === open ? [pageIcon, "check"] : [pageIcon],
          href,
        ]),
      );
      expect(await a11yViolations(screen.getByRole("menu"))).toEqual([]);
    },
  );

  // The app's own name is the label of a page the trail does not know.
  it("goes to the next page's trail with nothing between them", async () => {
    const { router } = await renderAt("/org/org-1/members", {});
    const seen: (string | null)[] = [];
    const observer = new MutationObserver(() =>
      seen.push(screen.getByRole("navigation").textContent),
    );
    observer.observe(document.body, { childList: true, subtree: true });
    await act(() => router.navigate({ to: "/settings" }));
    await crumb("Account Settings");
    observer.disconnect();
    expect([...new Set(seen)]).toEqual(["ProjectsAccount Settings"]);
  });

  it("marks what a Free service must upgrade for, as its sidebar does", async () => {
    const user = userEvent.setup();
    await renderAt("/services/srv-1/shell", {
      ...answers(),
      Server: { server: { ...SERVICES[0], plan: "free" } },
    });
    const shell = await crumb("Shell");
    expect(shell.querySelector("[data-upgrade-badge]")).toBeInTheDocument();
    await user.click(await arrow("Shell"));
    const marked = screen
      .getAllByRole("menuitem")
      .flatMap((row) => row.querySelector("[data-upgrade-badge]") ?? []);
    expect(marked.map((badge) => badge.closest("a")?.textContent)).toEqual([
      "Shell",
      "Disk",
      "One-Off Jobs",
    ]);

    // The badge's own link opens a page, and leaves no menu open over it.
    await user.hover(marked[1]);
    fireEvent.click(
      await screen.findByRole("link", { name: "Upgrade your compute plan" }),
    );
    expect(await crumb("Compute")).toBeInTheDocument();
    expect(screen.queryByRole("menu")).toBeNull();
  });

  it("puts Deploys before a deploy's own crumb", async () => {
    await renderAt("/services/srv-1/deploys/dep-1", {
      ...answers(),
      Server: { server: { ...SERVICES[0], ...IN_PRODUCTION } },
    });
    expect(trail()).toEqual([
      ["Projects", "folder-kanban"],
      ["Core", "folder-kanban"],
      ["Production", "boxes"],
      ["web_service-srv-1", "globe"],
      ["Deploys", "rocket"],
      ["dep-1", "rocket"],
    ]);
  });

  it.each([
    ["the service's not-found page", "/services/srv-gone", "srv-gone"],
    [
      "a page its pages do not hold",
      "/services/srv-1/plan",
      "web_service-srv-1",
    ],
    [
      "an environment group, which has one page",
      "/env-groups/evg-shared",
      "shared",
    ],
  ])("adds no page on %s", async (_, path, last) => {
    await renderAt(path, {
      ...answers(),
      Server: { server: path.includes("gone") ? null : SERVICES[0] },
      EnvGroup: { envGroup: ENV_GROUPS[0] },
    });
    expect(trail().at(-1)![0]).toBe(last);
  });
});

const servicePage = {
  ...answers(),
  Server: { server: { ...SERVICES[0], ...IN_PRODUCTION } },
};
const inProduction = { given: servicePage, path: "/services/srv-1/logs" };

/** A crumb on a page other than its own: where its name leads, and its menu. */
const LINKS: {
  kind: string;
  path: string;
  given: Given;
  name: string;
  href: string;
  menu: string;
}[] = [
  {
    kind: "a project's",
    ...inProduction,
    name: "Core",
    href: "/project/prj-1",
    menu: "Switch project",
  },
  {
    kind: "an environment's",
    ...inProduction,
    name: "Production",
    href: "/project/prj-1/environment/evm-production",
    menu: "Switch environment",
  },
  {
    kind: "a service's",
    ...inProduction,
    name: "web_service-srv-1",
    href: "/services/srv-1",
    menu: "Switch service",
  },
  {
    kind: "a static site's",
    path: "/static/srv-5/headers",
    given: { ...answers(), Server: { server: SERVICES[4] } },
    name: "static_site-srv-5",
    href: "/static/srv-5",
    menu: "Switch service",
  },
  {
    kind: "a Postgres's",
    path: "/databases/dpg-1/logs",
    given: {
      ...answers(),
      Database: {
        database: { __typename: "Database", id: "dpg-1", name: "orders" },
      },
    },
    name: "orders",
    href: "/databases/dpg-1",
    menu: "Switch service",
  },
  {
    kind: "a Key Value's",
    path: "/keyvalue/red-1/logs",
    given: {
      ...answers(),
      KeyValue: {
        keyValue: { __typename: "KeyValue", id: "red-1", name: "sessions" },
      },
    },
    name: "sessions",
    href: "/keyvalue/red-1",
    menu: "Switch service",
  },
  {
    kind: "a sandbox group's",
    path: "/sandbox-groups/sbg-1/settings",
    given: {
      ...answers(),
      SandboxGroup: {
        sandboxGroup: {
          __typename: "SandboxGroup",
          id: "sbg-1",
          name: "agents",
        },
      },
    },
    name: "agents",
    href: "/sandbox-groups/sbg-1",
    menu: "Switch sandbox group",
  },
  {
    kind: "a webhook's",
    path: "/webhook/whk-oldest/settings",
    given: {
      WebhookEndpoint: { webhookEndpoint: WEBHOOKS[0] },
      WebhookEndpoints: { webhookEndpoints: WEBHOOKS },
    },
    name: "oldest",
    href: "/webhook/whk-oldest",
    menu: "Switch webhook",
  },
  {
    kind: "a Blueprint's",
    path: "/blueprints/exs-1/settings",
    given: {
      Blueprint: {
        blueprint: { __typename: "Blueprint", id: "exs-1", name: "platform" },
      },
    },
    name: "platform",
    href: "/blueprints/exs-1",
    menu: "Switch Blueprint",
  },
  {
    kind: "a deploy's",
    path: "/services/srv-1/deploys/dep-1/rollback",
    given: servicePage,
    name: "dep-1",
    href: "/services/srv-1/deploys/dep-1",
    menu: "Switch deploy",
  },
  {
    kind: "the service's Deploys",
    path: "/services/srv-1/deploys/dep-1",
    given: servicePage,
    name: "Deploys",
    href: "/services/srv-1/deploys",
    menu: "Switch page",
  },
  {
    kind: "the project's Overview",
    path: "/project/prj-1/environment/evm-staging/settings",
    given: project(),
    name: "Overview",
    href: "/project/prj-1",
    menu: "Switch page",
  },
];

describe("a crumb's name and arrow (w3-routine/347)", () => {
  it.each(LINKS)(
    "opens $kind page from its name and its menu from the arrow, by pointer",
    async ({ path, given, name, href, menu }) => {
      const user = userEvent.setup();
      const { router } = await renderAt(path, given);
      const button = within(await crumb(name)).getByRole("button", {
        name: menu,
      });
      await user.click(button);
      expect(
        within(await screen.findByRole("menu")).getByText(menu),
      ).toBeInTheDocument();
      expect(router.state.location.pathname).toBe(path);
      await user.keyboard("{Escape}");
      await waitFor(() => expect(screen.queryByRole("menu")).toBeNull());

      const link = within(await crumb(name)).getByRole("link", { name });
      // The page is under its own, and not it.
      expect(link).not.toHaveAttribute("aria-current");
      await user.click(link);
      expect(router.state.location.pathname).toBe(href);
      expect(screen.queryByRole("menu")).toBeNull();
    },
  );

  it.each(LINKS)(
    "opens $kind page from its name and its menu from the arrow, by keyboard",
    async ({ path, given, name, href, menu }) => {
      const user = userEvent.setup();
      const { router } = await renderAt(path, given);
      const link = within(await crumb(name)).getByRole("link", { name });
      link.focus();
      await user.tab();
      expect(screen.getByRole("button", { name: menu })).toHaveFocus();
      await user.keyboard("{Enter}");
      expect(await screen.findByRole("menu")).toBeInTheDocument();
      await user.keyboard("{Escape}");
      await waitFor(() => expect(screen.queryByRole("menu")).toBeNull());

      await user.tab({ shift: true });
      expect(link).toHaveFocus();
      await user.keyboard("{Enter}");
      expect(router.state.location.pathname).toBe(href);
    },
  );

  it.each([
    ["a project", "/project/prj-1", project(), ["Core", "Overview"]],
    [
      "a project, whatever the search",
      "/project/prj-1?q=api",
      project(),
      ["Core", "Overview"],
    ],
    ["a page", "/services/srv-1/logs", servicePage, ["Logs"]],
    ["a deploy", "/services/srv-1/deploys/dep-1", servicePage, ["dep-1"]],
    [
      "an environment group",
      "/env-groups/evg-shared",
      { ...answers(), EnvGroup: { envGroup: ENV_GROUPS[0] } },
      ["shared"],
    ],
  ])(
    "leaves the name of %s plain text on its own page",
    async (_, path, given, names) => {
      await renderAt(path, given);
      for (const name of names) {
        const own = within(await crumb(name));
        expect(own.queryByRole("link")).toBeNull();
        expect(own.getByRole("button")).toBeInTheDocument();
      }
    },
  );

  it("links a build source's name, which has no menu, from its other pages", async () => {
    await renderAt("/build-sources/bds-1/services", buildSource({}));
    const name = await crumb("api");
    expect(name).toHaveAttribute("href", "/build-sources/bds-1");
    expect(within(name).queryByRole("button")).toBeNull();
  });

  it("has no accessibility violations", async () => {
    await renderAt(inProduction.path, inProduction.given);
    await crumb("Core");
    expect(
      await a11yViolations(
        screen.getByRole("navigation", { name: "Breadcrumbs" }),
      ),
    ).toEqual([]);
  });
});

const database = (more: Answers = {}) => ({
  ...answers(),
  Database: {
    database: { __typename: "Database", id: "dpg-1", name: "orders", ...more },
  },
});
const keyValue = (more: Answers = {}) => ({
  ...answers(),
  KeyValue: {
    keyValue: {
      __typename: "KeyValue",
      id: "red-1",
      name: "sessions",
      ...more,
    },
  },
});
const sandboxGroup = (more: Answers = {}) => ({
  ...answers(),
  SandboxGroup: {
    sandboxGroup: {
      __typename: "SandboxGroup",
      id: "sbg-1",
      name: "agents",
      ...more,
    },
  },
});
const envGroupPage = (group: (typeof ENV_GROUPS)[number]) => ({
  ...answers(),
  EnvGroup: { envGroup: group },
});

const PROJECTS_CRUMB = ["Projects", "folder-kanban", "/"];
const ENV_GROUPS_CRUMB = ["Environment Groups", "boxes", "/env-groups"];

/** Every kind of page: what its trail starts with (its name, icon and
 *  address), and the crumb after that. */
const FIRST: [
  kind: string,
  path: string,
  given: Given,
  first: string[],
  second: string,
][] = [
  ["a project", "/project/prj-1", project(), PROJECTS_CRUMB, "Core"],
  [
    "an environment's settings",
    "/project/prj-1/environment/evm-staging/settings",
    project(),
    PROJECTS_CRUMB,
    "Core",
  ],
  [
    "a service in a project",
    inProduction.path,
    inProduction.given,
    PROJECTS_CRUMB,
    "Core",
  ],
  [
    "a deploy of a service in a project",
    "/services/srv-1/deploys/dep-1",
    servicePage,
    PROJECTS_CRUMB,
    "Core",
  ],
  [
    "a service in no project",
    "/services/srv-loose",
    { ...answers(), Server: { server: SERVICES[6] } },
    PROJECTS_CRUMB,
    "web_service-srv-loose",
  ],
  [
    "a Postgres in a project",
    "/databases/dpg-1/logs",
    database(IN_PRODUCTION),
    PROJECTS_CRUMB,
    "Core",
  ],
  [
    "a Postgres in no project",
    "/databases/dpg-1",
    database(),
    PROJECTS_CRUMB,
    "orders",
  ],
  [
    "a Key Value in a project",
    "/keyvalue/red-1/logs",
    keyValue(IN_PRODUCTION),
    PROJECTS_CRUMB,
    "Core",
  ],
  [
    "a Key Value in no project",
    "/keyvalue/red-1",
    keyValue(),
    PROJECTS_CRUMB,
    "sessions",
  ],
  [
    "a sandbox group in a project",
    "/sandbox-groups/sbg-1/images",
    sandboxGroup({ environmentId: "evm-production" }),
    PROJECTS_CRUMB,
    "Core",
  ],
  [
    "a sandbox group in no project",
    "/sandbox-groups/sbg-1",
    sandboxGroup(),
    ["Sandbox Groups", "box", "/sandbox-groups"],
    "agents",
  ],
  [
    "an environment group in a project",
    "/env-groups/evg-payments",
    envGroupPage(ENV_GROUPS[1]),
    ENV_GROUPS_CRUMB,
    "Core",
  ],
  [
    "an environment group in no project",
    "/env-groups/evg-shared",
    envGroupPage(ENV_GROUPS[0]),
    ENV_GROUPS_CRUMB,
    "shared",
  ],
  [
    "a Blueprint",
    "/blueprints/exs-1/syncs",
    {
      Blueprint: {
        blueprint: { __typename: "Blueprint", id: "exs-1", name: "platform" },
      },
    },
    ["Blueprints", "layers", "/blueprints"],
    "platform",
  ],
  [
    "a build source",
    "/build-sources/bds-1/services",
    buildSource({}),
    ["Build Sources", "package", "/build-sources"],
    "api",
  ],
  [
    "a webhook",
    "/webhook/whk-oldest/settings",
    { WebhookEndpoint: { webhookEndpoint: WEBHOOKS[0] } },
    PROJECTS_CRUMB,
    "Webhooks",
  ],
  ["an organization", "/org/org-1/members", {}, PROJECTS_CRUMB, "Members"],
  ["a create page", "/web/new", {}, PROJECTS_CRUMB, "New Web Service"],
  [
    "an environment's create page",
    "/project/prj-1/environment/evm-staging/web/new",
    project(),
    PROJECTS_CRUMB,
    "Core",
  ],
  [
    "an environment's New Environment Group page",
    "/project/prj-1/environment/evm-staging/new/env-group",
    project(),
    PROJECTS_CRUMB,
    "Core",
  ],
  ["the service types", "/new", {}, PROJECTS_CRUMB, "New Service"],
  ["the account", "/settings", {}, PROJECTS_CRUMB, "Account Settings"],
];

describe("the trail's first crumb (w3-routine/348)", () => {
  it.each(FIRST)(
    "leads from %s to where it is listed, by an icon alone",
    async (_, path, given, [name, icon, href], second) => {
      const user = userEvent.setup();
      const { router } = await renderAt(path, given);
      await crumb(second);
      const [first, next] = crumbs();
      expect(next).toHaveTextContent(second);
      expect(first).toHaveAccessibleName(name);
      expect(icons(first)).toEqual([icon]);
      expect(within(first as HTMLElement).getByText(name)).toHaveClass(
        "sr-only",
      );

      await user.click(first);
      expect(router.state.location.pathname).toBe(href);
    },
  );
});

describe("PageCrumb", () => {
  it("draws the only page a menu would list as a crumb alone", async () => {
    await renderAt("/project/prj-1", {}, () => (
      <PageCrumb
        pages={[
          {
            key: "logs",
            name: "Logs",
            icon: ScrollText,
            open: true,
            link: (props) => <a href="/logs" {...props} />,
          },
        ]}
      />
    ));
    expect(screen.getByText("Logs")).toBeInTheDocument();
    expect(screen.queryByRole("button")).toBeNull();
  });
});
