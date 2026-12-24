import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import {
  act,
  fireEvent,
  render,
  renderHook,
  screen,
} from "@testing-library/react";
import type { LogsQueryVariables } from "@/graphql/definitions";
import { setupVirtualGeometry } from "@/test/virtual-geometry";
import { BuildLogPanel } from "@/features/build-sources/components/build-log-panel";
import { DeployLogPanel } from "@/features/deploys/components/deploy-log-panel";
import { useBuildLogs } from "@/features/build-sources/hooks/use-build-logs";
import { useDeployLogs } from "@/features/deploys/hooks/use-deploy-logs";
import { FakeEventSource } from "@/test/mocks/event-source";
import type { EventSourceFactory } from "../../hooks/use-live-logs";
import { EMPTY_LOG_FILTERS } from "../../types";

vi.mock("@/features/workspaces/context/hooks", async () =>
  (await import("@/test/mocks/workspace")).mockWorkspaceContext(),
);
const older = vi.fn();
const polls = vi.fn();
vi.mock("@apollo/client/react", () => ({
  useQuery: (
    _: unknown,
    {
      variables,
      pollInterval,
      skip,
    }: { variables: LogsQueryVariables; pollInterval?: number; skip?: boolean },
  ) => {
    if (!skip) polls(pollInterval);
    return read(variables);
  },
  useApolloClient: () => ({ query: older }),
}));
setupVirtualGeometry();

const stamp = (n: number) =>
  new Date(Date.UTC(2026, 11, 1, 0, 0, n)).toISOString();
const windowProps = {
  startTime: stamp(0),
  endTime: stamp(600),
  followBuild: false,
};
const posix = "/build [[:digit:]]+/";
const rows = Array.from({ length: 500 }, (_, i) => ({
  timestamp: stamp(i + 1),
  id: String(i + 1),
  type: "build",
  level: "info",
  message: i === 19 ? "early build \u001b[32m418\u001b[0m" : "step " + (i + 1),
}));
const cache = new Map<string, ReturnType<typeof page>>();
const reads: LogsQueryVariables[] = [];

// A server that recognizes the fixture's searches and pages *after* matching.
// A neighboring build in the window also contains the marker.
function page(v: LogsQueryVariables) {
  let matches = rows.filter((r) => r.timestamp <= (v.endTime ?? stamp(600)));
  if (v.text === posix) matches = matches.filter((r) => r.id === "20");
  if (v.text === "step*")
    matches = matches.filter((r) => r.message.startsWith("step"));
  if (v.text === "missing") matches = [];
  if (v.type !== "build") matches = [];
  else if (!v.deployId && !v.build)
    matches.push({ ...rows[19], id: "other", message: "neighbor build 123" });
  const partial =
    v.type === "build" && v.text === "partial" && v.endTime === stamp(600);
  const logs = partial ? [] : matches.slice(-100);
  return {
    data: {
      logs: {
        logs,
        hasMore: partial || matches.length > logs.length,
        nextStartTime: stamp(0),
        nextEndTime: partial ? stamp(20) : stamp(Number(logs[0]?.id ?? 1) - 1),
      },
    },
    loading: false,
    error:
      v.text === "/[/" ? new Error("invalid regular expression") : undefined,
  };
}
function read(v: LogsQueryVariables) {
  reads.push(v);
  const key = JSON.stringify(v);
  if (!cache.has(key)) cache.set(key, page(v));
  return cache.get(key)!;
}
beforeEach(() => {
  vi.useFakeTimers();
  reads.length = 0;
  polls.mockClear();
  cache.clear();
  older
    .mockReset()
    .mockImplementation(({ variables }) => Promise.resolve(read(variables)));
});
afterEach(() => {
  vi.useRealTimers();
});

function search(value: string) {
  fireEvent.change(screen.getByRole("textbox", { name: "Search logs" }), {
    target: { value },
  });
  fireEvent.keyDown(screen.getByRole("textbox", { name: "Search logs" }), {
    key: "Enter",
  });
}

function useDeployReader(text: string, open?: EventSourceFactory) {
  return useDeployLogs(
    "srv-web",
    stamp(0),
    stamp(600),
    true,
    !!open,
    open,
    "dep-first",
    undefined,
    { ...EMPTY_LOG_FILTERS, text, level: "info" },
  );
}
function useSourceReader(text: string, open?: EventSourceFactory) {
  return useBuildLogs({
    ...windowProps,
    buildSourceId: "bds-one",
    buildId: "bld-first",
    filters: { ...EMPTY_LOG_FILTERS, text, level: "info" },
    followBuild: !!open,
    createEventSource: open,
  });
}

// A typed slug is sent as the id it names on the service (w6/353).
it("forwards a typed instance slug with the display predicate on all deploy sources", () => {
  render(
    <DeployLogPanel
      {...windowProps}
      resource="srv-web"
      hasPreDeploy
      deployId="dep-first"
    />,
  );
  reads.length = 0;
  search("instance:abcde level:info step*");
  for (const type of ["build", "predeploy", "app"]) {
    expect(reads).toContainEqual(
      expect.objectContaining({
        type,
        text: "step*",
        textMode: "display",
        level: ["info"],
        instance: ["srv-web-abcde"],
      }),
    );
  }
});

it("does not offer older build pages when only Application logs are shown", () => {
  render(
    <DeployLogPanel
      {...windowProps}
      resource="srv-web"
      hasPreDeploy
      deployId="dep-first"
      logTypes={["app"]}
    />,
  );
  search("step*");
  expect(screen.queryByRole("button", { name: "Load older" })).toBeNull();
  expect(screen.getByText("No matching logs")).toBeInTheDocument();
});

describe.each(["deploy", "source"] as const)("%s build search", (kind) => {
  const deploy = kind === "deploy";
  const scope = deploy
    ? { resource: "srv-web", deployId: "dep-first" }
    : { resource: "bds-one", build: ["bld-first"] };
  const panel = () =>
    render(
      deploy ? (
        <DeployLogPanel
          {...windowProps}
          resource="srv-web"
          hasPreDeploy
          deployId="dep-first"
        />
      ) : (
        <BuildLogPanel
          {...windowProps}
          buildSourceId="bds-one"
          buildId="bld-first"
        />
      ),
    );
  const useReader = deploy ? useDeployReader : useSourceReader;
  it("discards an unfinished expression when switching builds", () => {
    const { rerender } = panel();
    const input = () => screen.getByRole("textbox", { name: "Search logs" });
    fireEvent.change(input(), { target: { value: "/[/" } });
    act(() => vi.advanceTimersByTime(900));
    expect(reads.some((v) => v.text)).toBe(false);
    expect(screen.queryByRole("alert")).toBeNull();
    rerender(
      deploy ? (
        <DeployLogPanel
          {...windowProps}
          resource="srv-web"
          hasPreDeploy
          deployId="dep-next"
        />
      ) : (
        <BuildLogPanel
          {...windowProps}
          buildSourceId="bds-one"
          buildId="bld-next"
        />
      ),
    );
    expect(input()).toHaveValue("");
    fireEvent.keyDown(input(), { key: "Enter" });
    expect(reads.some((v) => v.text)).toBe(false);
  });

  it("finds the colored line 20 via RE2 without paging, handles errors and clears", () => {
    panel();
    expect(screen.queryByText("418")).toBeNull();
    reads.length = 0;
    search("level:info " + posix);
    expect(reads).toContainEqual(
      expect.objectContaining({
        ...scope,
        type: "build",
        text: posix,
        textMode: "display",
        level: ["info"],
      }),
    );
    expect(screen.getByText("418")).toBeInTheDocument();
    expect(screen.queryByText("neighbor build 123")).toBeNull();
    expect(older).not.toHaveBeenCalled();
    search("missing");
    expect(screen.getByText("No matching logs")).toBeInTheDocument();
    search("/[/");
    expect(screen.getByRole("alert")).toBeInTheDocument();
    expect(screen.queryByText("No matching logs")).toBeNull();
    search("");
    fireEvent.click(
      screen.getByRole("button", { name: "Remove level filter" }),
    );
    const v = reads.filter((r) => r.type === "build").at(-1);
    expect(v?.text).toBeUndefined();
    expect(v?.textMode).toBeUndefined();
    expect(v?.level).toBeUndefined();
    expect(
      screen.getByRole("button", { name: "Load older" }),
    ).toBeInTheDocument();
  });

  it("preserves the scoped query on every page without losing or repeating matches", async () => {
    const { result } = renderHook(() => useReader("step*"));
    for (let i = 0; i < 4; i++) {
      expect(result.current.hasMore).toBe(true);
      await act(async () => result.current.loadOlder());
    }
    expect(result.current.hasMore).toBe(false);
    expect(result.current.lines.map((l) => l.message)).toEqual(
      rows.filter((r) => r.id !== "20").map((r) => r.message),
    );
    for (const [{ variables }] of older.mock.calls) {
      expect(variables).toMatchObject({
        ...scope,
        text: "step*",
        textMode: "display",
        level: ["info"],
        limit: 100,
      });
    }
  });

  it("does not call a partial empty page a miss and retrieves the continuation", async () => {
    panel();
    search("partial");
    expect(screen.queryByText("No matching logs")).toBeNull();
    expect(screen.getByRole("status")).toHaveTextContent(/keep searching/);
    await act(async () => {
      fireEvent.click(screen.getByRole("button", { name: "Load older" }));
    });
    expect(screen.getByText("418")).toBeInTheDocument();
  });

  it("stops on a stalled continuation, reports it and allows a retry", async () => {
    panel();
    search("partial");
    older.mockResolvedValueOnce(
      page({
        type: "build",
        text: "partial",
        deployId: "dep-first",
        endTime: stamp(600),
      }),
    );
    const next = () =>
      act(async () => {
        fireEvent.click(screen.getByRole("button", { name: "Load older" }));
      });
    await next();
    expect(older).toHaveBeenCalledTimes(1);
    expect(screen.getByRole("alert")).toBeInTheDocument();
    expect(screen.queryByText("No matching logs")).toBeNull();
    await next();
    expect(screen.getByText("418")).toBeInTheDocument();
  });

  it("keeps displaced matches when a poll overtakes a pending page", async () => {
    const { result, rerender } = renderHook(() => useReader("step*"));
    let finish!: () => void;
    older.mockImplementationOnce(
      ({ variables }) =>
        new Promise((resolve) => {
          finish = () => resolve(read(variables));
        }),
    );
    act(() => result.current.loadOlder());
    const key = JSON.stringify(reads[0]);
    const refreshed = page(reads[0]);
    refreshed.data.logs.logs.shift();
    refreshed.data.logs.logs.push({
      ...rows[499],
      id: "501",
      message: "step 501",
      timestamp: stamp(501),
    });
    cache.set(key, refreshed);
    rerender();
    await act(async () => finish());
    expect(result.current.lines.map((line) => line.message)).toEqual(
      Array.from({ length: 201 }, (_, i) => "step " + (301 + i)),
    );
  });

  it("drops a pending page and old stream on search change, deduplicates the replay", async () => {
    const sources: FakeEventSource[] = [];
    const open = (url: string) => {
      const source = new FakeEventSource(url);
      sources.push(source);
      return source;
    };
    let finish!: () => void;
    older.mockImplementationOnce(
      ({ variables }) =>
        new Promise((resolve) => {
          finish = () => resolve(read(variables));
        }),
    );
    const { result, rerender } = renderHook(
      (text: string) => useReader(text, open),
      { initialProps: "  literal  " },
    );
    expect(reads[0].text).toBe("  literal  ");
    act(() => result.current.loadOlder());
    const emit = (source: FakeEventSource, row: (typeof rows)[number]) =>
      source.frame({ ...row, labels: [{ name: "type", value: "build" }] });
    act(() => emit(sources[0], rows[4]));
    rerender(posix);
    expect(sources[0].closed).toBe(true);
    const current = sources.at(-1)!;
    expect(
      Object.fromEntries(
        new URL(current.url, "https://example.org").searchParams,
      ),
    ).toMatchObject({
      type: "build",
      // A deploy's build is its own bld- id, as a Build Source's (w6/m1167).
      build: "bld-first",
      startTime: stamp(0),
      text: posix,
      textMode: "display",
      level: "info",
    });
    await act(async () => finish());
    act(() => {
      emit(current, rows[19]);
      emit(current, {
        ...rows[19],
        id: "new",
        timestamp: stamp(501),
        message: "build 419",
      });
      vi.advanceTimersByTime(150);
    });
    expect(result.current.lines.map((l) => l.message)).toEqual([
      rows[19].message,
      "build 419",
    ]);
  });
});

describe("opening a deploy match in context", () => {
  const range = {
    startTime: stamp(-580),
    endTime: stamp(620),
    center: stamp(20),
    recordId: "20",
    maximized: true,
  };
  const open = vi.fn((url: string) => new FakeEventSource(url));
  function context(serviceWide = false) {
    return render(
      <DeployLogPanel
        resource="srv-web"
        deployId="dep-first"
        hasPreDeploy
        followBuild
        createEventSource={open}
        startTime={range.startTime}
        endTime={range.endTime}
        range={{ ...range, serviceWide }}
      />,
    );
  }
  it("pages only the scoped build to the exact ID and keeps all sources fixed", async () => {
    const twin = { ...rows[19], id: "twin" };
    older.mockImplementation(
      ({ variables }: { variables: LogsQueryVariables }) => {
        const result = read(variables);
        // Entries arrive newest first. Put an identical record immediately
        // before the selected one in display order.
        if (!result.data.logs.hasMore)
          result.data.logs.logs.splice(20, 0, twin);
        return Promise.resolve(result);
      },
    );
    context();
    await act(async () => {
      await vi.advanceTimersByTimeAsync(20_000);
    });
    expect(older).toHaveBeenCalledTimes(4);
    for (const v of reads) {
      expect(v.resource).toBe("srv-web");
      expect(v.deployId).toBe(v.type === "app" ? undefined : "dep-first");
      expect(v.text).toBeFalsy();
    }
    for (const type of ["build", "app", "predeploy"]) {
      expect(reads).toContainEqual(
        expect.objectContaining({
          type,
          startTime: range.startTime,
          endTime: range.endTime,
        }),
      );
    }
    expect(open).not.toHaveBeenCalled();
    expect(polls.mock.calls.every(([interval]) => interval === 0)).toBe(true);
    expect(
      screen.getByRole("button", { name: "Exit full screen" }),
    ).toBeInTheDocument();
    const marks = document.querySelectorAll("[data-marked]");
    expect(screen.getAllByText("418")).toHaveLength(2);
    expect(marks).toHaveLength(1);
    expect(marks[0]).toHaveAttribute("data-index", "20");
    expect(marks[0]).toHaveTextContent("418");
  });
  it("keeps a deliberately service-wide read across deploys", async () => {
    context(true);
    await act(async () => {});
    expect(reads.every((v) => !v.deployId)).toBe(true);
  });
  it.each(["stalled", "error", "expired"] as const)(
    "stops on a %s cursor and leaves available rows readable",
    async (kind) => {
      older.mockImplementationOnce(
        ({ variables }: { variables: LogsQueryVariables }) => {
          if (kind === "error")
            return Promise.reject(new Error("history unavailable"));
          const result = read(variables);
          result.data.logs.nextEndTime =
            kind === "expired" ? stamp(19) : variables.endTime!;
          return Promise.resolve(result);
        },
      );
      context();
      await act(async () => {
        await vi.advanceTimersByTimeAsync(20_000);
      });
      expect(older).toHaveBeenCalledTimes(1);
      expect(document.querySelector("[data-marked]")).toBeNull();
      expect(document.querySelector("[data-index]")).toHaveTextContent("step");
      expect(
        screen.getByRole("button", { name: "Load older" }),
      ).toBeInTheDocument();
    },
  );
});
