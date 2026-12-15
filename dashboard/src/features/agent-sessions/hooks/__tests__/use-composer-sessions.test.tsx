import { afterEach, describe, it, expect, vi } from "vitest";
import { act, cleanup, renderHook, waitFor } from "@testing-library/react";
import {
  ApolloClient,
  ApolloLink,
  InMemoryCache,
  Observable,
} from "@apollo/client";
import { ApolloProvider } from "@apollo/client/react";
import { apolloCacheConfig } from "@/common/apollo/cache";
import {
  wireSessionDetail,
  wireSessionSummary,
} from "@/test/mocks/agent-session";
import { memoryStorage } from "@/test/mocks/storage";
import { sessionTitle } from "../../lib/mapper";
import { useSidebarSessions } from "../use-sidebar-sessions";
import {
  useComposerSessions,
  useMentionSessions,
} from "../use-composer-sessions";

vi.mock("@/features/workspaces/context/hooks", () => ({
  useWorkspace: () => ({ currentWorkspaceId: "tea-1" }),
}));
afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  vi.useRealTimers();
});

function mount(mine: boolean, rows: string[]) {
  const storage = memoryStorage();
  if (!mine) storage.setItem("bex.agentSessions.sidebarOwner.tea-1", "all");
  vi.stubGlobal("localStorage", storage);
  const operations: string[] = [];
  const client = new ApolloClient({
    cache: new InMemoryCache(apolloCacheConfig),
    link: new ApolloLink(({ operationName, variables }) => {
      operations.push(
        operationName === "AgentSessions"
          ? (variables.mine ? "mine" : "all") + "-" + variables.limit
          : operationName!,
      );
      const agentSessions = rows
        .filter((id) => !variables.mine || id === "mine")
        .map((id) => {
          const row = wireSessionDetail([], { id }).agentSession!;
          row.agentConfig.task = id + " session";
          return wireSessionSummary(row);
        });
      return new Observable((observer) => {
        observer.next({ data: { agentSessions } });
        observer.complete();
      });
    }),
  });
  const hook = renderHook(
    (open: boolean) => ({
      rail: useSidebarSessions(),
      composer: useComposerSessions(true),
      picker: useMentionSessions(open),
    }),
    {
      initialProps: false,
      wrapper: ({ children }) => (
        <ApolloProvider client={client}>{children}</ApolloProvider>
      ),
    },
  );
  return { ...hook, operations };
}

describe("composer and sidebar session reads", () => {
  it("keeps polling live sessions after switching from Mine to Everyone", async () => {
    vi.useFakeTimers();
    const { result, operations } = mount(true, ["mine", "another"]);
    await act(() => vi.advanceTimersByTimeAsync(30));
    act(() => result.current.rail.setOwnerFilter("all"));
    await act(() => vi.advanceTimersByTimeAsync(30));
    expect(operations.splice(0)).toEqual(["mine-20", "all-20"]);
    await act(() => vi.advanceTimersByTimeAsync(5000));
    expect(operations).toEqual(["all-20"]);
  });

  it.each([true, false])(
    "shares the rail page on mount (mine=%s) and loads all mentions only on demand",
    async (mine) => {
      const { result, operations, rerender } = mount(mine, ["mine", "another"]);
      await waitFor(() => expect(result.current.rail.loading).toBe(false));
      expect(result.current.composer.sessions).toEqual(
        result.current.rail.sessions,
      );
      expect(result.current.composer.showExamples).toBe(false);
      expect(operations).toEqual([mine ? "mine-20" : "all-20"]);
      rerender(true);
      await waitFor(() =>
        expect(result.current.picker.sessions?.map(sessionTitle)).toEqual([
          "mine session",
          "another session",
        ]),
      );
      rerender(true);
      expect(operations).toEqual([mine ? "mine-20" : "all-20", "all-50"]);
    },
  );
  it.each([
    { rows: [], show: true },
    { rows: ["another"], show: false },
  ])(
    "checks workspace presence when Mine is empty ($show)",
    async ({ rows, show }) => {
      const { result, operations } = mount(true, rows);
      await waitFor(() =>
        expect(operations).toEqual(["mine-20", "AgentSessionPresence"]),
      );
      await waitFor(() =>
        expect(result.current.composer.showExamples).toBe(show),
      );
    },
  );
});
