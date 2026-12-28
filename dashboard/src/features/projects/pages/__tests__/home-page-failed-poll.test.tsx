import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { act, render, screen } from "@testing-library/react";
import { ApolloProvider } from "@apollo/client/react";
import {
  RouterProvider,
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
} from "@tanstack/react-router";
import { RESOURCE_POLL_INTERVAL_MS } from "@/common/lib/polling";
import { HomePage } from "@/features/projects/pages/home-page";
import { fakeBexApi, type Answers } from "@/test/fake-bex-api";

/**
 * Overview over the real list hooks and their poll timers (w39/m1): a failed
 * poll of one list, or of all, leaves every row and card, and says so.
 */

vi.mock("@/common/components/dashboard-layout", () => ({
  DashboardLayout: ({ children }: { children: React.ReactNode }) => children,
}));
vi.mock("@/features/workspaces/context/hooks", async () => {
  const { mockWorkspaceContext } = await import("@/test/mocks/workspace");
  return mockWorkspaceContext();
});

const STALE = "Couldn't refresh this page. Showing the last loaded details.";
const UNREAD = "Some resources couldn't be loaded.";
const LISTS = ["Services", "Databases", "KeyValues", "Projects"] as const;
const ANSWERS: Record<(typeof LISTS)[number] | "SandboxGroups", Answers> = {
  Services: {
    services: [
      {
        __typename: "Service",
        id: "srv-1",
        name: "web-one",
        type: "web_service",
      },
    ],
  },
  Databases: {
    databases: [{ __typename: "Database", id: "dpg-1", name: "db-one" }],
  },
  KeyValues: {
    keyValues: [{ __typename: "KeyValue", id: "red-1", name: "kv-one" }],
  },
  Projects: {
    projects: [
      {
        __typename: "Project",
        id: "prj-1",
        name: "project-one",
        serviceIds: [],
        databaseIds: [],
        keyValueIds: [],
      },
    ],
  },
  SandboxGroups: { sandboxGroups: [] },
};

const tick = (ms: number) => act(() => vi.advanceTimersByTimeAsync(ms));
const nextPoll = () => tick(RESOURCE_POLL_INTERVAL_MS * 2);

beforeEach(() => {
  vi.useFakeTimers();
});
afterEach(() => {
  vi.useRealTimers();
});

async function openOverview(
  overrides: Record<string, Answers | "fail" | "refuse"> = {},
) {
  const answers: Record<string, Answers | "fail" | "refuse"> = {
    ...ANSWERS,
    ...overrides,
  };
  const { client } = fakeBexApi(answers);
  const root = createRootRoute();
  const router = createRouter({
    routeTree: root.addChildren([
      createRoute({
        getParentRoute: () => root,
        path: "/",
        component: HomePage,
      }),
    ]),
    history: createMemoryHistory({ initialEntries: ["/"] }),
    context: { client: {} as never, session: null },
  });
  render(
    <ApolloProvider client={client}>
      <RouterProvider router={router} />
    </ApolloProvider>,
  );
  await tick(200);
  return answers;
}

function expectEveryRow() {
  for (const name of ["web-one", "db-one", "kv-one", "project-one"]) {
    expect(screen.getAllByText(name).length).toBeGreaterThan(0);
  }
}

describe("Overview through a failed poll (w39/m1)", () => {
  it.each([...LISTS.map((list) => [list]), [...LISTS]])(
    "keeps every row and says so when %s fails",
    async (...failing) => {
      const answers = await openOverview();
      expectEveryRow();
      expect(screen.queryByText(STALE)).toBeNull();

      for (const list of failing) answers[list] = "fail";
      await nextPoll();
      expectEveryRow();
      expect(screen.getByText(STALE)).toBeInTheDocument();

      Object.assign(answers, ANSWERS);
      await nextPoll();
      expectEveryRow();
      expect(screen.queryByText(STALE)).toBeNull();
    },
  );

  // A refused list keeps nothing, so its section says so in place of its rows,
  // as on Render (unread-lists.test.tsx, w6/478).
  it("drops the rows of a list that is refused", async () => {
    const answers = await openOverview();
    answers.Services = "refuse";
    await nextPoll();
    expect(screen.queryByText("web-one")).toBeNull();
    expect(
      screen.getByText("We couldn't load your ungrouped services"),
    ).toBeInTheDocument();
    expect(screen.getByText(UNREAD)).toBeInTheDocument();
    expect(screen.getByText("project-one")).toBeInTheDocument();
  });
});
