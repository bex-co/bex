import { afterEach, describe, expect, it, vi } from "vitest";
import {
  act,
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from "@testing-library/react";
import {
  ApolloClient,
  ApolloLink,
  InMemoryCache,
  Observable,
} from "@apollo/client";
import { ApolloProvider } from "@apollo/client/react";
import {
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
  RouterProvider,
} from "@tanstack/react-router";
import { SavedSearchType } from "@/graphql/definitions";
import { setupVirtualGeometry } from "@/test/virtual-geometry";
import { FakeEventSource } from "@/test/mocks/event-source";
import { Route as Application } from "../project.$projectId.observability.logs.application";
import { Route as Request } from "../project.$projectId.observability.logs.request";

vi.mock("@/features/workspaces/context/hooks", async () =>
  (await import("@/test/mocks/workspace")).mockWorkspaceContext(),
);
vi.mock("@/features/projects/hooks/use-project", () => ({
  useProject: () => ({
    project: { serviceIds: ["srv-one"], databaseIds: [], keyValueIds: [] },
    loading: false,
  }),
}));
vi.mock("@/features/logs/components/observability-view-actions", () => ({
  ObservabilityViewActions: () => null,
}));
vi.mock("@/features/logs/hooks/use-log-retention", () => ({
  useLogRetentionBound: () => undefined,
}));
vi.mock("@/features/logs/hooks/use-log-label-values", () => ({
  useProjectLogLabelDiscovery: () => ({ values: [] }),
}));
setupVirtualGeometry();
afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

const saved = {
  version: 1,
  filters: [{ field: "ENVIRONMENT", operator: "IS", values: ["evm-one"] }],
};
const path = "/project/prj-one/observability/logs/";
const input = () => screen.getByLabelText("Search logs");
const submit = (value: string) => {
  fireEvent.change(input(), { target: { value } });
  fireEvent.keyDown(input(), { key: "Enter" });
};
const custom = "2026-12-01@01:02:03~2026-12-01@02:03:04";

describe.each([
  ["application", Application, SavedSearchType.ApplicationLogs, "app"],
  ["request", Request, SavedSearchType.RequestLogs, "request"],
] as const)("Project %s log URL", (kind, route, type, logType) => {
  async function open(href: string) {
    const reads: Record<string, unknown>[] = [];
    const tails: URLSearchParams[] = [];
    vi.stubGlobal(
      "EventSource",
      class extends FakeEventSource {
        constructor(url: string) {
          super(url);
          tails.push(new URL(url, "https://example.org").searchParams);
        }
      },
    );
    const client = new ApolloClient({
      cache: new InMemoryCache(),
      link: new ApolloLink(
        ({ operationName, variables }) =>
          new Observable<ApolloLink.Result>((observer) => {
            if (operationName === "SavedSearches")
              observer.next({
                data: {
                  savedSearches: ["svs-default", "svs-next"].map((id) => ({
                    __typename: "SavedSearch",
                    id,
                    type,
                    name: id,
                    filters: saved,
                  })),
                },
              });
            else if (operationName === "Logs") {
              reads.push(variables);
              observer.next({
                data: {
                  logs: {
                    __typename: "LogList",
                    hasMore: false,
                    nextStartTime: "",
                    nextEndTime: "",
                    logs: [],
                    resources: [
                      {
                        __typename: "LogResource",
                        id: "srv-one",
                        name: "one",
                        type: "web_service",
                        environmentId: "evm-one",
                      },
                    ],
                  },
                },
              });
            } else throw new Error("Unexpected operation " + operationName);
            observer.complete();
          }),
      ),
    });
    const root = createRootRoute();
    const page = createRoute({
      getParentRoute: () => root,
      path: "/project/$projectId/observability/logs/" + kind,
      component: route.options.component,
      validateSearch: route.options.validateSearch,
      beforeLoad: (ctx) => route.options.beforeLoad?.(ctx as never),
    });
    const router = createRouter({
      routeTree: root.addChildren([page]),
      history: createMemoryHistory({ initialEntries: [href] }),
      context: { client, session: null },
    });
    render(
      <ApolloProvider client={client}>
        <RouterProvider router={router} />
      </ApolloProvider>,
    );
    await screen.findByLabelText("Search logs", undefined, { timeout: 5000 });
    await waitFor(() => expect(reads.length).toBeGreaterThan(0));
    return {
      router,
      reads,
      tails,
      params: () => new URLSearchParams(router.state.location.searchStr),
    };
  }

  it("keeps temporary labels, numeric-looking text and a UTC window through default selection and reload", async () => {
    const labels = JSON.stringify([
      ["LEVEL", "error"],
      ["METHOD", "GET"],
    ]);
    const { router, reads, params } = await open(
      path + kind + "?r=" + custom + "&q=404&l=" + encodeURIComponent(labels),
    );
    const want = {
      project: "prj-one",
      filterDocument: saved,
      type: logType,
      level: ["error"],
      text: "404",
      startTime: "2026-12-01T01:02:03.000Z",
      endTime: "2026-12-01T02:03:04.000Z",
    };
    expect(reads).toHaveLength(1);
    expect(reads[0]).toMatchObject(want);
    expect(reads[0].method).toEqual(kind === "request" ? ["GET"] : undefined);
    expect(params().get("savedSearchId")).toBe("svs-default");
    expect(input()).toHaveValue("404");
    expect(
      screen.getByRole("button", { name: "level: error" }),
    ).toBeInTheDocument();
    expect(Boolean(screen.queryByRole("button", { name: "method: GET" }))).toBe(
      kind === "request",
    );
    expect(router.history.length).toBe(1);
    const link = router.state.location.href;
    cleanup();
    const reopened = await open(link);
    expect(reopened.reads).toEqual(reads);
    expect(input()).toHaveValue("404");
  });

  it("replaces on text-only and chip-only submissions and restores the same live subscription", async () => {
    const { router, reads, params, tails } = await open(
      path + kind + "?savedSearchId=svs-default&r=live",
    );
    const replace = vi.spyOn(router.history, "replace");
    const text = "boot + 50% & = #";
    submit(text);
    await waitFor(() =>
      expect(router.state.location.search).toMatchObject({ q: text }),
    );
    expect(replace).toHaveBeenCalledTimes(1);
    submit("level:warning " + text);
    await waitFor(() =>
      expect(params().get("l")).toBe(JSON.stringify([["LEVEL", "warning"]])),
    );
    expect(replace).toHaveBeenCalledTimes(2);
    expect(reads.at(-1)).toMatchObject({
      text,
      level: ["warning"],
      filterDocument: saved,
    });
    expect(tails.at(-1)?.get("level")).toBe("warning");
    const link = router.state.location.href;
    cleanup();
    const reopened = await open(link);
    expect(reopened.reads[0]).toMatchObject({
      text,
      level: ["warning"],
      type: logType,
      filterDocument: saved,
    });
    expect(reopened.tails[0].get("text")).toBe(text);
    expect(JSON.parse(reopened.tails[0].get("filterDocument")!)).toEqual(saved);
    fireEvent.click(
      screen.getByRole("button", { name: "Remove level filter" }),
    );
    await waitFor(() => expect(reopened.params().has("l")).toBe(false));
    expect(input()).toHaveValue(text);
    submit("");
    await waitFor(() => expect(reopened.params().has("q")).toBe(false));
    expect(Object.fromEntries(reopened.params())).toEqual({
      savedSearchId: "svs-default",
      r: "live",
    });
  });

  it("keeps a legacy interval and context mark until the first filter change", async () => {
    const { params, reads } = await open(
      path +
        kind +
        "?savedSearchId=svs-default&r=custom&rangeStart=2026-12-01T01:02:03Z&rangeEnd=2026-12-01T02:03:04Z&contextLine=id:line",
    );
    expect(reads[0]).toMatchObject({
      startTime: "2026-12-01T01:02:03.000Z",
      endTime: "2026-12-01T02:03:04.000Z",
    });
    submit("");
    expect(params().get("contextLine")).toBe("id:line");
    submit("needle");
    await waitFor(() => expect(params().get("q")).toBe("needle"));
    expect(Object.fromEntries(params())).toEqual({
      savedSearchId: "svs-default",
      r: custom,
      q: "needle",
    });
  });

  it("drops an unfinished draft on Back, Forward and deliberate view switches", async () => {
    const { router, reads } = await open(
      path + kind + "?savedSearchId=svs-default&r=live&q=first",
    );
    await act(async () => {
      router.history.push(
        path + kind + "?savedSearchId=svs-default&r=live&q=second",
      );
    });
    await waitFor(() => expect(input()).toHaveValue("second"));
    fireEvent.change(input(), { target: { value: "unfinished" } });
    await act(async () => router.history.back());
    await waitFor(() => expect(input()).toHaveValue("first"));
    await act(async () => router.history.forward());
    await waitFor(() => expect(input()).toHaveValue("second"));
    expect(reads.every((v) => v.text === "first" || v.text === "second")).toBe(
      true,
    );
    await act(async () =>
      router.history.push(path + kind + "?savedSearchId=svs-next&r=live"),
    );
    await waitFor(() => expect(input()).toHaveValue(""));
    expect(reads.at(-1)?.text).toBeUndefined();
  });
});
