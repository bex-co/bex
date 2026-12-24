import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { act, cleanup, render, screen, waitFor } from "@testing-library/react";
import {
  ApolloClient,
  ApolloLink,
  InMemoryCache,
  Observable,
} from "@apollo/client";
import { ApolloProvider } from "@apollo/client/react";
import { toast } from "sonner";
import { downloadTextFile } from "@/common/lib/download-file";
import type { LogDownloadTarget } from "../../lib/log-download";
import { useDownloadLogs, type LogDownload } from "../use-download-logs";

vi.unmock("@/features/logs/hooks/use-download-logs");
vi.mock("@/common/lib/download-file", () => ({
  downloadTextFile: vi.fn(),
}));
vi.mock("sonner", () => ({
  toast: { warning: vi.fn(), error: vi.fn(), success: vi.fn() },
}));

// w4/m885: Render's Download logs reads a deploy's or a build's window
// oldest first, a page at a time, and saves it as a `.log` file; no line,
// a failed read, the 200,000-line cap and the plan's window each answer as
// Render's does.

const CREATED = "2026-12-09T10:00:00.000Z";
const T0 = Date.parse(CREATED);

interface Answers {
  /** Lines per leg type, each `{ts, message}`, oldest first. */
  lines?: Record<string, string[]>;
  fail?: boolean;
  retentionDays?: number | null;
}

interface Asked {
  variables: Record<string, unknown>;
}

function stamp(n: number): string {
  return new Date(T0 + n * 1000).toISOString();
}

function client(answers: Answers, asked: Asked[]) {
  return new ApolloClient({
    cache: new InMemoryCache(),
    link: new ApolloLink(
      (operation) =>
        new Observable<ApolloLink.Result>((observer) => {
          if (operation.operationName === "Logs") {
            const variables = operation.variables;
            asked.push({ variables });
            if (answers.fail) {
              observer.error(new Error("store down"));
              return;
            }
            const type = String(variables.type);
            const all = answers.lines?.[type] ?? [];
            // Line n is stamped n seconds after T0: the first one at or after
            // the asked start, without scanning a 200,000-line leg each read.
            const from = Math.max(
              0,
              Math.ceil((Date.parse(String(variables.startTime)) - T0) / 1000),
            );
            const size = Number(variables.limit);
            const page = all
              .slice(from, from + size)
              .map((message, n) => ({ timestamp: stamp(from + n), message }));
            const last = page.at(-1);
            observer.next({
              data: {
                logs: {
                  __typename: "LogList",
                  hasMore: all.length - from > size,
                  nextStartTime: last
                    ? new Date(Date.parse(last.timestamp) + 1).toISOString()
                    : String(variables.startTime),
                  nextEndTime: String(variables.endTime ?? ""),
                  resources: null,
                  logs: page.map((l) => ({
                    __typename: "LogEntry",
                    id: `${type}-${l.timestamp}`,
                    timestamp: l.timestamp,
                    message: l.message,
                    resource: null,
                    type,
                    instance: null,
                    level: null,
                    method: null,
                    statusCode: null,
                    host: null,
                    path: null,
                  })),
                },
              },
            });
          } else {
            asked.push({ variables: operation.variables });
            const days = answers.retentionDays;
            observer.next({
              data: {
                logRetention: days
                  ? {
                      __typename: "LogRetention",
                      plan: "hobby",
                      days,
                      visibleFrom: null,
                      upgradePlan: null,
                      upgradeDays: null,
                    }
                  : null,
              },
            });
          }
          observer.complete();
        }),
    ),
  });
}

const deployTarget = (
  overrides: Partial<LogDownloadTarget> = {},
): LogDownloadTarget => ({
  retentionResource: "srv-web",
  start: "2026-12-09T09:59:00.000Z",
  end: "2026-12-09T11:01:00.000Z",
  fileName: "web-deploy-abc1234-2026-12-09-1000.log",
  legs: [
    { resource: "srv-web", type: "build", deployId: "dep-1" },
    { resource: "srv-web", type: "app" },
  ],
  ...overrides,
});

let latest: LogDownload | undefined;

function Probe({ target }: { target: LogDownloadTarget | undefined }) {
  latest = useDownloadLogs(target);
  return (
    <p data-testid="probe">
      {latest ? `${latest.state}|${latest.expiredAfterDays ?? "-"}` : "no item"}
    </p>
  );
}

function mount(answers: Answers, target: LogDownloadTarget | undefined) {
  const asked: Asked[] = [];
  render(
    <ApolloProvider client={client(answers, asked)}>
      <Probe target={target} />
    </ApolloProvider>,
  );
  return asked;
}

const probe = () => screen.getByTestId("probe").textContent;
const logsAsked = (asked: Asked[]) =>
  asked.filter((a) => "direction" in a.variables);

beforeEach(() => {
  // Only the clock is fixed: the plan's window is counted back from it.
  vi.useFakeTimers({
    toFake: ["Date"],
    now: Date.parse("2026-12-09T12:00:00Z"),
  });
  latest = undefined;
  vi.mocked(downloadTextFile).mockClear();
  vi.mocked(toast.warning).mockClear();
  vi.mocked(toast.error).mockClear();
});
afterEach(() => {
  cleanup();
  vi.useRealTimers();
});

describe("useDownloadLogs", () => {
  it("offers nothing without a target", () => {
    mount({}, undefined);
    expect(probe()).toBe("no item");
  });

  it("saves a 2,500-line deploy as one file, read forward 1,000 lines a page as Render's", async () => {
    const app = Array.from({ length: 2500 }, (_, n) => `app ${n}`);
    const asked = mount({ lines: { app, build: [] } }, deployTarget());
    act(() => latest?.download());
    await waitFor(() => expect(probe()).toBe("downloaded|-"));
    expect(downloadTextFile).toHaveBeenCalledOnce();
    const [fileName, text] = vi.mocked(downloadTextFile).mock.calls[0];
    expect(fileName).toBe("web-deploy-abc1234-2026-12-09-1000.log");
    const rows = text.split("\n");
    expect(rows).toHaveLength(2500);
    expect(rows[0]).toBe(`${stamp(0)} app 0`);
    expect(rows[2499]).toBe(`${stamp(2499)} app 2499`);
    // Each leg reads forward from the window's start, scoped as given.
    const reads = logsAsked(asked);
    expect(reads[0].variables).toMatchObject({
      resource: "srv-web",
      type: "build",
      deployId: "dep-1",
      startTime: "2026-12-09T09:59:00.000Z",
      endTime: "2026-12-09T11:01:00.000Z",
      limit: 1000,
      direction: "forward",
    });
    expect(reads.filter((r) => r.variables.type === "app")).toHaveLength(3);
    expect(toast.warning).not.toHaveBeenCalled();
  });

  it("reads `No logs to download` when the window holds no line, then Download logs again", async () => {
    mount({ lines: {} }, deployTarget());
    act(() => latest?.download());
    await waitFor(() => expect(probe()).toBe("empty|-"));
    expect(downloadTextFile).not.toHaveBeenCalled();
    await waitFor(() => expect(probe()).toBe("idle|-"), { timeout: 3000 });
  });

  it("reads Failed to download with Render's toast when a read fails", async () => {
    mount({ fail: true }, deployTarget());
    act(() => latest?.download());
    await waitFor(() => expect(probe()).toBe("failed|-"));
    expect(toast.error).toHaveBeenCalledWith("Failed to download logs");
    expect(downloadTextFile).not.toHaveBeenCalled();
  });

  it("saves the first 200,000 lines of a longer window in at most 200 reads a leg, with Render's warning", async () => {
    const build = Array.from({ length: 200_010 }, (_, n) => `b${n}`);
    const asked = mount({ lines: { build } }, deployTarget());
    act(() => latest?.download());
    await waitFor(() => expect(probe()).toBe("downloaded|-"), {
      timeout: 15_000,
    });
    const text = vi.mocked(downloadTextFile).mock.calls[0][1];
    expect(text.split("\n")).toHaveLength(200_000);
    const reads = logsAsked(asked);
    expect(reads.filter((r) => r.variables.type === "build")).toHaveLength(200);
    expect(reads.filter((r) => r.variables.type === "app")).toHaveLength(1);
    expect(toast.warning).toHaveBeenCalledWith(
      "Downloaded the first 200,000 lines. Narrow the time range to get the rest.",
    );
  }, 30_000);

  it("is disabled with the plan's days, and reads nothing, once the plan no longer keeps the window", async () => {
    const asked = mount(
      { retentionDays: 7, lines: { app: ["old"] } },
      deployTarget({
        start: "2026-11-01T00:00:00.000Z",
        end: "2026-11-01T01:00:00.000Z",
      }),
    );
    await waitFor(() => expect(probe()).toBe("idle|7"));
    act(() => latest?.download());
    expect(probe()).toBe("idle|7");
    expect(logsAsked(asked)).toHaveLength(0);
  });

  it("starts the read at the plan's oldest kept moment, and never expires a running deploy", async () => {
    const asked = mount(
      { retentionDays: 7, lines: { app: ["x"] } },
      deployTarget({ start: "2026-01-01T00:00:00.000Z", end: null }),
    );
    // The plan's window arrives before the click, as on the page.
    await waitFor(() => expect(asked.length).toBeGreaterThan(0));
    await act(async () => {});
    expect(probe()).toBe("idle|-");
    act(() => latest?.download());
    await waitFor(() => expect(probe()).not.toBe("downloading|-"));
    const first = logsAsked(asked)[0].variables;
    const floor = Date.now() - 7 * 24 * 60 * 60 * 1000;
    expect(Math.abs(Date.parse(String(first.startTime)) - floor)).toBeLessThan(
      60_000,
    );
    expect(first.endTime).toBeNull();
  });
});
