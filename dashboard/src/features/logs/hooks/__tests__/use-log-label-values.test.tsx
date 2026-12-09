import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { act, cleanup, render, screen } from "@testing-library/react";
import {
  ApolloClient,
  ApolloLink,
  InMemoryCache,
  Observable,
} from "@apollo/client";
import { ApolloProvider } from "@apollo/client/react";
import { RESOURCE_POLL_INTERVAL_MS } from "@/common/lib/polling";
import {
  discoveryStartTime,
  useLogLabelDiscovery,
  useProjectLogLabelDiscovery,
} from "../use-log-label-values";

// w4/178: discovery refreshes while the page stays open, keeps its last
// answer through a transient failure, and skips work while the tab is hidden.

type Reply = { values?: string[]; fail?: boolean };

// `regions` answers the project's Region picker read (w8/427), which a
// project discovery without the open view's region asks first; every other
// operation is a label read, counted and recorded.
function transport(replies: Reply[], regions: string[] = ["oregon"]) {
  let calls = 0;
  const variables: Record<string, unknown>[] = [];
  const regionReads: Record<string, unknown>[] = [];
  const client = new ApolloClient({
    cache: new InMemoryCache(),
    link: new ApolloLink(
      (operation) =>
        new Observable<ApolloLink.Result>((observer) => {
          if (operation.operationName === "ProjectRegions") {
            regionReads.push(operation.variables);
            observer.next({ data: { projectRegions: regions } });
            observer.complete();
            return;
          }
          variables.push(operation.variables);
          const reply = replies[Math.min(calls, replies.length - 1)];
          calls++;
          if (reply.fail) {
            observer.error(new Error("log store unavailable"));
            return;
          }
          observer.next({ data: { logLabelValues: reply.values ?? [] } });
          observer.complete();
        }),
    ),
  });
  return { client, calls: () => calls, variables, regionReads };
}

function Probe() {
  const { values, resolved } = useLogLabelDiscovery("srv-1", "method");
  return (
    <p data-testid="probe">
      {resolved ? "resolved" : "unresolved"}:{values.join(",")}
    </p>
  );
}

function mount(client: ApolloClient) {
  render(
    <ApolloProvider client={client}>
      <Probe />
    </ApolloProvider>,
  );
}

async function tick(ms: number) {
  await act(async () => {
    await vi.advanceTimersByTimeAsync(ms);
  });
}

const probe = () => screen.getByTestId("probe").textContent;

beforeEach(() => {
  vi.useFakeTimers();
});
afterEach(() => {
  cleanup();
  vi.useRealTimers();
  Object.defineProperty(document, "hidden", {
    configurable: true,
    value: false,
  });
});

describe("useLogLabelDiscovery freshness", () => {
  it("offers a method first seen after mount on the next poll", async () => {
    const { client } = transport([
      { values: [] },
      { values: ["GET"] },
      { values: ["GET", "OPTIONS"] },
    ]);
    mount(client);
    await tick(0);
    expect(probe()).toBe("resolved:");
    await tick(RESOURCE_POLL_INTERVAL_MS);
    expect(probe()).toBe("resolved:GET");
    await tick(RESOURCE_POLL_INTERVAL_MS);
    expect(probe()).toBe("resolved:GET,OPTIONS");
  });

  it("keeps the last answer through a transient poll failure", async () => {
    const { client } = transport([
      { values: ["GET", "TRACE"] },
      { fail: true },
      { values: ["GET", "TRACE", "HEAD"] },
    ]);
    mount(client);
    await tick(0);
    expect(probe()).toBe("resolved:GET,TRACE");
    await tick(RESOURCE_POLL_INTERVAL_MS);
    expect(probe()).toBe("resolved:GET,TRACE");
    await tick(RESOURCE_POLL_INTERVAL_MS);
    expect(probe()).toBe("resolved:GET,TRACE,HEAD");
  });

  it("stays unresolved when discovery has never answered", async () => {
    const { client } = transport([{ fail: true }]);
    mount(client);
    await tick(0);
    expect(probe()).toBe("unresolved:");
  });

  it("skips polls while the tab is hidden and resumes when visible", async () => {
    const { client, calls } = transport([
      { values: ["GET"] },
      { values: ["GET", "POST"] },
    ]);
    mount(client);
    await tick(0);
    expect(calls()).toBe(1);
    Object.defineProperty(document, "hidden", {
      configurable: true,
      value: true,
    });
    await tick(RESOURCE_POLL_INTERVAL_MS * 3);
    expect(calls()).toBe(1);
    expect(probe()).toBe("resolved:GET");
    Object.defineProperty(document, "hidden", {
      configurable: true,
      value: false,
    });
    await tick(RESOURCE_POLL_INTERVAL_MS);
    expect(calls()).toBe(2);
    expect(probe()).toBe("resolved:GET,POST");
  });
});

// w4/m883: the explorer's search, path and host narrow a picker's values to
// the lines they match, as Render's logValues does. The text is matched as the
// rows show it, and a narrowed read scans lines, so it is not polled.
describe("useLogLabelDiscovery line filters", () => {
  function NarrowedProbe() {
    const { values, resolved } = useLogLabelDiscovery("srv-1", "statusCode", {
      lineFilters: { text: "boom", path: "/api/*", host: "" },
    });
    return (
      <p data-testid="probe">
        {resolved ? "resolved" : "unresolved"}:{values.join(",")}
      </p>
    );
  }

  it("sends the search, path and host, and reads once per search", async () => {
    vi.setSystemTime(new Date("2026-11-19T12:34:56Z"));
    const { client, calls, variables } = transport([
      { values: ["500"] },
      { values: ["500", "503"] },
    ]);
    render(
      <ApolloProvider client={client}>
        <NarrowedProbe />
      </ApolloProvider>,
    );
    await tick(0);
    expect(probe()).toBe("resolved:500");
    expect(variables[0]).toEqual({
      resource: "srv-1",
      label: "statusCode",
      startTime: "2026-11-12T13:00:00.000Z",
      text: "boom",
      textMode: "display",
      path: ["/api/*"],
    });
    await tick(RESOURCE_POLL_INTERVAL_MS * 3);
    expect(calls()).toBe(1);
  });
});

// w5/197: a logLabelValues read without a startTime covers only the last hour,
// as Render's does, so discovery names its own window: the shortest plan's
// seven days, rounded up to the hour so polls within an hour share one query.
describe("useLogLabelDiscovery window", () => {
  it("rounds the seven-day start up to the hour", () => {
    expect(discoveryStartTime(Date.parse("2026-11-19T12:34:56Z"))).toBe(
      "2026-11-12T13:00:00.000Z",
    );
    expect(discoveryStartTime(Date.parse("2026-11-19T12:00:00Z"))).toBe(
      "2026-11-12T12:00:00.000Z",
    );
  });

  it("asks for seven days and keeps the start across polls within the hour", async () => {
    vi.setSystemTime(new Date("2026-11-19T12:34:56Z"));
    const { client, variables } = transport([{ values: ["GET"] }]);
    mount(client);
    await tick(0);
    await tick(RESOURCE_POLL_INTERVAL_MS);
    expect(variables.length).toBeGreaterThanOrEqual(2);
    for (const v of variables) {
      expect(v).toEqual({
        resource: "srv-1",
        label: "method",
        startTime: "2026-11-12T13:00:00.000Z",
      });
    }
  });
});

// w3/079: the Edit view's Instance picker reads the project's values once,
// over the same seven days, for the view's log type.
describe("useProjectLogLabelDiscovery", () => {
  function ProjectProbe({ region }: { region?: string }) {
    const { values, status } = useProjectLogLabelDiscovery(
      "prj-1",
      "instance",
      "request",
      region,
    );
    return (
      <p data-testid="probe">
        {status}:{values.join(",")}
      </p>
    );
  }

  function mountProject(client: ApolloClient, region?: string) {
    render(
      <ApolloProvider client={client}>
        <ProjectProbe region={region} />
      </ApolloProvider>,
    );
  }

  it("reads the project's values for the view's log type in its first region, once", async () => {
    vi.setSystemTime(new Date("2026-11-19T12:34:56Z"));
    const { client, calls, variables, regionReads } = transport(
      [{ values: ["srv-1-a", "dpg-2-b"] }],
      ["frankfurt", "oregon"],
    );
    mountProject(client);
    expect(probe()).toBe("loading:");
    await tick(0);
    await tick(0);
    expect(probe()).toBe("ready:srv-1-a,dpg-2-b");
    // New View from the sidebar has no open view: Render's logValues reads
    // one region, so the picker reads the region a view opens on (w8/427).
    expect(regionReads).toEqual([{ projectId: "prj-1" }]);
    expect(variables).toEqual([
      {
        project: "prj-1",
        label: "instance",
        type: "request",
        startTime: "2026-11-12T13:00:00.000Z",
        region: "frankfurt",
      },
    ]);
    await tick(RESOURCE_POLL_INTERVAL_MS * 3);
    expect(calls()).toBe(1);
  });

  it("reads the region the open view's picker names, without asking for the project's", async () => {
    vi.setSystemTime(new Date("2026-11-19T12:34:56Z"));
    const { client, variables, regionReads } = transport([
      { values: ["srv-9-a"] },
    ]);
    mountProject(client, "singapore");
    await tick(0);
    expect(probe()).toBe("ready:srv-9-a");
    expect(regionReads).toEqual([]);
    expect(variables).toMatchObject([{ region: "singapore" }]);
  });

  it("reports a read that failed", async () => {
    const { client } = transport([{ fail: true }]);
    mountProject(client);
    await tick(0);
    expect(probe()).toBe("failed:");
  });
});
