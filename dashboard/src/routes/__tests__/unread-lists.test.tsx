import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { act, fireEvent, render, screen } from "@testing-library/react";
import { ApolloLink } from "@apollo/client";
import { ApolloProvider } from "@apollo/client/react";
import {
  RouterProvider,
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
} from "@tanstack/react-router";
import { mergeMap, timer } from "rxjs";
import { RESOURCE_POLL_INTERVAL_MS } from "@/common/lib/polling";
import { BlueprintsPage } from "@/features/blueprints/pages/blueprints-page";
import { EnvGroupsPage } from "@/features/env-groups/pages/env-groups-page";
import { HomePage } from "@/features/projects/pages/home-page";
import { fakeBexApi, type Answers } from "@/test/fake-bex-api";
import { transportError } from "@/test/log-read-failures";
import { codedGraphQLError } from "@/test/mocks/apollo";
import { Route as BillingRoute } from "../billing";
import { Route as BlueprintsRoute } from "../blueprints";
import { Route as EnvGroupsRoute } from "../env-groups";
import { Route as OverviewRoute } from "../index";
import { Route as WebhooksRoute } from "../webhooks";

/**
 * The Overview, Blueprints and Environment Groups with a list they could not
 * read (w6/478): each route's own loader and hooks over a real Apollo client,
 * so a failure takes the path it takes in a browser.
 */

vi.mock("@/common/components/dashboard-layout", () => ({
  DashboardLayout: ({ children }: { children: React.ReactNode }) => children,
}));
vi.mock("@/features/workspaces/context/hooks", async () => {
  const { mockWorkspaceContext } = await import("@/test/mocks/workspace");
  return mockWorkspaceContext("tea-1");
});

const STALE = "Couldn't refresh this page. Showing the last loaded details.";
const SHORT = "Some resources couldn't be loaded.";
const ALL_UNREAD = "We couldn't load your projects and services";
const PROJECTS_UNREAD = "We couldn't load your projects";
const UNGROUPED_UNREAD = "We couldn't load your ungrouped services";
const FORBIDDEN =
  "You don't have permission to view this workspace's resources.";

/** Each kind of failure, as bex-api or the transport answers it, and Render's
 *  sentence for it. */
const FAILURES: [string, () => Error, string][] = [
  ["a refused read", () => codedGraphQLError("FORBIDDEN"), FORBIDDEN],
  [
    "an outage",
    () => transportError(503),
    "bex is having trouble loading this page. Try again in a few minutes.",
  ],
  [
    "a throttled read",
    () => codedGraphQLError("RATE_LIMITED"),
    "Too many requests. Wait a moment, then try again.",
  ],
  [
    "a lost connection",
    () => new TypeError("Failed to fetch"),
    "Check your internet connection, then try again.",
  ],
  [
    "any other failure",
    () => codedGraphQLError("INTERNAL"),
    "Something went wrong on our end. Try again, and contact support if it keeps happening.",
  ],
];

const row = (__typename: string, id: string, name: string, more = {}) => ({
  __typename,
  id,
  name,
  ...more,
});
const ANSWERS: Record<string, Answers> = {
  Services: {
    services: [
      row("Service", "srv-1", "web-one", { projectId: "prj-1" }),
      row("Service", "srv-2", "web-two"),
    ],
  },
  Databases: {
    databases: [
      row("Database", "dpg-1", "db-one", { projectId: "prj-1" }),
      row("Database", "dpg-2", "db-two"),
    ],
  },
  KeyValues: {
    keyValues: [
      row("KeyValue", "red-1", "kv-one", { projectId: "prj-1" }),
      row("KeyValue", "red-2", "kv-two"),
    ],
  },
  Projects: {
    projects: [
      row("Project", "prj-1", "project-one", {
        serviceIds: ["srv-1"],
        databaseIds: ["dpg-1"],
        keyValueIds: ["red-1"],
      }),
    ],
  },
  SandboxGroups: { sandboxGroups: [] },
  Blueprints: { blueprints: [row("Blueprint", "exs-1", "blueprint-one")] },
  EnvGroups: { envGroups: [row("EnvGroup", "evg-1", "group-one")] },
  EnvGroupScopeIndex: { projects: [], environments: [] },
};

interface Page {
  path: string;
  component: () => React.ReactNode;
  route: { options: unknown };
  lists: string[];
  title: string;
  /** What only the page with its rows shows. */
  shown: string;
  /** The answers of a workspace with nothing in it, and what it says. */
  empty: Record<string, Answers>;
  emptyTitle: string;
}

const OVERVIEW: Page = {
  path: "/",
  component: HomePage,
  route: OverviewRoute,
  lists: ["Services", "Databases", "KeyValues", "Projects"],
  title: ALL_UNREAD,
  shown: "web-two",
  empty: {
    Services: { services: [] },
    Databases: { databases: [] },
    KeyValues: { keyValues: [] },
    Projects: { projects: [] },
  },
  emptyTitle: "No resources yet",
};
const ENV_GROUPS: Page = {
  path: "/env-groups",
  component: EnvGroupsPage,
  route: EnvGroupsRoute,
  lists: ["EnvGroups"],
  title: "We couldn't load your environment groups",
  shown: "group-one",
  empty: { EnvGroups: { envGroups: [] } },
  emptyTitle: "You have no environment groups.",
};
const BLUEPRINTS: Page = {
  path: "/blueprints",
  component: BlueprintsPage,
  route: BlueprintsRoute,
  lists: ["Blueprints"],
  title: "We couldn't load your Blueprints",
  shown: "blueprint-one",
  empty: { Blueprints: { blueprints: [] } },
  emptyTitle: "You haven't created any Blueprint instances yet.",
};
const PAGES = [OVERVIEW, BLUEPRINTS, ENV_GROUPS].map(
  (page) => [page.path, page] as const,
);

const tick = (ms: number) => act(() => vi.advanceTimersByTimeAsync(ms));
/** How long bex-api takes to answer. */
const ANSWER_MS = 1_000;

beforeEach(() => {
  vi.useFakeTimers();
});
afterEach(() => {
  vi.useRealTimers();
});

type Overrides = Record<string, Answers | "fail" | "refuse" | Error>;

const failing = (lists: string[], error: Error): Overrides =>
  Object.fromEntries(lists.map((list) => [list, error]));

/** Opens a page as a navigation does: its loader reads, then it mounts. */
function start(
  page: Pick<Page, "path" | "component" | "route">,
  overrides: Overrides,
) {
  const answers: Overrides = { ...ANSWERS, ...overrides };
  const { client, asked } = fakeBexApi(answers);
  const answer = client.link;
  client.setLink(
    new ApolloLink((operation) =>
      timer(ANSWER_MS).pipe(
        mergeMap(() => ApolloLink.execute(answer, operation, { client })),
      ),
    ),
  );
  const loader = (
    page.route.options as {
      loader: (args: object) => Promise<unknown> | undefined;
    }
  ).loader;
  const root = createRootRoute();
  const router = createRouter({
    routeTree: root.addChildren([
      createRoute({
        getParentRoute: () => root,
        path: page.path,
        component: page.component,
        loader: () =>
          loader({ context: { client, workspaceId: "tea-1" }, cause: "enter" }),
      }),
    ]),
    history: createMemoryHistory({ initialEntries: [page.path] }),
    context: { client: {} as never, session: null },
  });
  render(
    <ApolloProvider client={client}>
      <RouterProvider router={router} />
    </ApolloProvider>,
  );
  return { answers, asked };
}

/** `start`, up to the end of the loader's read: the page's own of a list the
 *  loader could not get follows. */
async function open(page: Page, overrides: Overrides = {}) {
  const started = start(page, overrides);
  await tick(ANSWER_MS + 50);
  return started;
}

const settled = () => tick(ANSWER_MS + 50);
const tryAgain = () => screen.getByRole("button", { name: "Try again" });
const inAlert = (text: string) =>
  expect(
    screen
      .getAllByRole("alert")
      .some((alert) => alert.textContent?.includes(text)),
  ).toBe(true);

describe.each(PAGES)("%s with its lists unread", (_path, page) => {
  it.each(FAILURES)("names %s and reads again", async (_name, error, body) => {
    const { answers } = await open(page, failing(page.lists, error()));
    await settled();
    expect(screen.getByText(page.title)).toBeInTheDocument();
    inAlert(body);
    expect(screen.queryByText(page.emptyTitle)).toBeNull();

    Object.assign(answers, ANSWERS);
    fireEvent.click(tryAgain());
    await settled();
    expect(screen.getAllByText(page.shown).length).toBeGreaterThan(0);
    expect(screen.queryByText(page.title)).toBeNull();
    expect(screen.queryByRole("alert")).toBeNull();
  });

  it("waits for the first read, and stays through a retry and a poll", async () => {
    await open(page, failing(page.lists, codedGraphQLError("INTERNAL")));
    // The loader's read has failed; the page's own is under way.
    expect(screen.queryByText(page.title)).toBeNull();
    expect(screen.queryByText(page.emptyTitle)).toBeNull();
    await settled();
    const title = screen.getByText(page.title);

    fireEvent.click(tryAgain());
    await tick(ANSWER_MS / 2);
    expect(tryAgain()).toBeDisabled();
    expect(title).toBeInTheDocument();
    await settled();
    expect(tryAgain()).toBeEnabled();
    expect(title).toBeInTheDocument();

    // Through a whole poll, its request included.
    for (let ms = 0; ms < RESOURCE_POLL_INTERVAL_MS * 2; ms += 500) {
      await tick(500);
      expect(title).toBeInTheDocument();
    }
  });

  it.each(["its rows", "its empty state"])(
    "keeps %s through a failed refresh",
    async (kind) => {
      const [answered, kept] =
        kind === "its rows" ? [{}, page.shown] : [page.empty, page.emptyTitle];
      const { answers } = await open(page, answered);
      expect(screen.getAllByText(kept).length).toBeGreaterThan(0);
      expect(screen.queryByText(STALE)).toBeNull();

      Object.assign(answers, failing(page.lists, transportError(502)));
      await tick(RESOURCE_POLL_INTERVAL_MS * 2);
      expect(screen.getAllByText(kept).length).toBeGreaterThan(0);
      expect(screen.getByText(STALE)).toBeInTheDocument();
      expect(screen.queryByText(page.title)).toBeNull();

      Object.assign(answers, ANSWERS, answered);
      fireEvent.click(tryAgain());
      await settled();
      expect(screen.queryByText(STALE)).toBeNull();
    },
  );

  it("asks an expired session to sign in", async () => {
    await open(page, failing(page.lists, transportError(401)));
    await settled();
    expect(screen.getByText("Your session has expired")).toBeInTheDocument();
    expect(screen.queryByText(page.title)).toBeNull();
  });
});

describe("the Overview with one section unread", () => {
  it("draws the projects' failure in their place, and lists what is in none", async () => {
    await open(OVERVIEW, { Projects: "refuse" });
    await settled();
    expect(screen.getByText(PROJECTS_UNREAD)).toBeInTheDocument();
    inAlert(FORBIDDEN);
    for (const name of ["web-two", "db-two", "kv-two"]) {
      expect(screen.getAllByText(name).length).toBeGreaterThan(0);
    }
    // In a project, so not ungrouped, though the project itself is unread.
    for (const name of ["web-one", "db-one", "kv-one"]) {
      expect(screen.queryByText(name)).toBeNull();
    }
    expect(screen.queryByText(SHORT)).toBeNull();
  });

  it.each(["Services", "Databases", "KeyValues"])(
    "draws the ungrouped resources' failure in their place when %s fails",
    async (list) => {
      const { asked } = await open(OVERVIEW, { [list]: "refuse" });
      await settled();
      expect(screen.getByText(UNGROUPED_UNREAD)).toBeInTheDocument();
      expect(screen.getByText("project-one")).toBeInTheDocument();
      expect(screen.queryByRole("table")).toBeNull();
      // The card counts the resources that were read.
      expect(screen.getByText(SHORT)).toBeInTheDocument();

      asked.length = 0;
      fireEvent.click(tryAgain());
      await settled();
      expect(asked.map((read) => read.name)).toEqual([list]);
    },
  );
});

it("keeps Environment Groups' own state for a deployment without a secret store", async () => {
  await open(ENV_GROUPS, {
    EnvGroups: codedGraphQLError("SECRETS_UNAVAILABLE"),
  });
  await settled();
  expect(
    screen.getByText("The secret store isn't configured for this deployment."),
  ).toBeInTheDocument();
  expect(screen.queryByText(ENV_GROUPS.title)).toBeNull();
  expect(screen.queryByRole("button", { name: "Try again" })).toBeNull();
});

/** Their own sentences, but the same rule: a read the loader was refused must
 *  not reach the page as an empty answer. */
it.each([
  ["/webhooks", WebhooksRoute, "WebhookEndpoints", "Couldn't load webhooks"],
  ["/billing", BillingRoute, "Usage", "Could not load usage"],
])(
  "%s says its read failed",
  async (path, route, read, title) => {
    // These two load their code on entry, which fake time does not advance.
    vi.useRealTimers();
    start(
      { path, route, component: route.options.component as Page["component"] },
      { [read]: codedGraphQLError("INTERNAL") },
    );
    expect(
      await screen.findByText(title, {}, { timeout: 15_000 }),
    ).toBeInTheDocument();
  },
  20_000,
);
