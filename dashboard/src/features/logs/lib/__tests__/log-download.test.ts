import { describe, expect, it, vi } from "vitest";
import type { LogLine } from "../../types";
import { parseAnsi } from "../ansi";
import { toLogLine } from "../map";
import {
  LOG_DOWNLOAD_MAX_LINES,
  LOG_DOWNLOAD_PAGE_SIZE,
  logDownloadFileName,
  logDownloadText,
  logsExpired,
  readLogsForward,
  retainedStart,
  type LogDownloadPage,
} from "../log-download";

// w4/m885: Render's Download logs (its useDownloadLogs-*.js) reads a deploy's
// or a build's window oldest first, stops at 200,000 lines, and names the
// file from its parts and the deploy's or build's creation.

const T0 = Date.parse("2026-12-09T10:00:00.000Z");

function line(n: number, overrides: Partial<LogLine> = {}): LogLine {
  return {
    key: `id:${overrides.type ?? "app"}-${n}`,
    timestamp: new Date(T0 + n * 1000).toISOString(),
    instance: "",
    message: `line ${n}`,
    spans: null,
    resource: "",
    type: "app",
    level: "",
    method: "",
    statusCode: "",
    host: "",
    path: "",
    ...overrides,
  };
}

/** A leg of `lines` (oldest first), served `pageSize` at a time from the
 *  asked start on, with Render's forward cursor (the instant after the
 *  page's newest line). */
function leg(lines: LogLine[], pageSize = 100) {
  const asked: string[] = [];
  const read = vi.fn(async (startTime: string): Promise<LogDownloadPage> => {
    asked.push(startTime);
    // The first line at or after the start: a 200,000-line leg is read 200
    // times, so this does not scan it.
    const at = Date.parse(startTime);
    let from = 0;
    for (let to = lines.length; from < to;) {
      const mid = (from + to) >> 1;
      if (Date.parse(lines[mid].timestamp) < at) from = mid + 1;
      else to = mid;
    }
    const page = lines.slice(from, from + pageSize);
    const last = page.at(-1);
    return {
      lines: page,
      hasMore: lines.length - from > pageSize,
      nextStartTime: last
        ? new Date(Date.parse(last.timestamp) + 1).toISOString()
        : startTime,
    };
  });
  return { start: new Date(T0).toISOString(), read, asked };
}

describe("logDownloadFileName", () => {
  it("joins Render's cleaned parts and the creation's minute, ending in .log", () => {
    // TZ=UTC in the test runner, so the browser's zone is UTC here.
    expect(
      logDownloadFileName(
        ["My Web_App", "deploy", "abc1234"],
        "2026-12-09T14:30:59.999Z",
      ),
    ).toBe("my-web_app-deploy-abc1234-2026-12-09-1430.log");
  });

  it("drops a missing or empty part and trims dashes and dots from each", () => {
    expect(
      logDownloadFileName(
        ["..Api (prod)!", "build", null, undefined, "", "--"],
        "2026-01-02T03:04:00Z",
      ),
    ).toBe("api-prod-build-2026-01-02-0304.log");
  });

  it("leaves the time out when there is none", () => {
    expect(logDownloadFileName(["web", "deploy", "abc1234"], null)).toBe(
      "web-deploy-abc1234.log",
    );
  });
});

describe("logsExpired and retainedStart", () => {
  const now = Date.parse("2026-12-09T12:00:00Z");

  it("expires a window that ended before the plan's days, never an open one", () => {
    expect(logsExpired("2026-12-01T11:59:00Z", 7, now)).toBe(true);
    expect(logsExpired("2026-12-02T12:01:00Z", 7, now)).toBe(false);
    expect(logsExpired(null, 7, now)).toBe(false);
  });

  it("floors a start older than the plan's days at the oldest kept moment", () => {
    expect(retainedStart("2026-12-01T00:00:00.000Z", 7, now)).toBe(
      "2026-12-02T12:00:00.000Z",
    );
    expect(retainedStart("2026-12-05T00:00:00.000Z", 7, now)).toBe(
      "2026-12-05T00:00:00.000Z",
    );
    // No plan applies (local dev): the server reads it all, and so do we.
    expect(retainedStart("2026-01-01T00:00:00.000Z", undefined, now)).toBe(
      "2026-01-01T00:00:00.000Z",
    );
  });
});

describe("readLogsForward", () => {
  it("reads a 2,500-line window oldest first, a page at a time, to its end", async () => {
    const all = Array.from({ length: 2500 }, (_, n) => line(n));
    const app = leg(all);
    const { lines, truncated } = await readLogsForward([app]);
    expect(truncated).toBe(false);
    expect(lines).toEqual(all);
    expect(app.read).toHaveBeenCalledTimes(25);
    // Each page asks from the instant after the previous page's newest line.
    expect(app.asked[1]).toBe(new Date(T0 + 99_000 + 1).toISOString());
  });

  it("merges legs in time order and keeps one copy of a line two legs return", async () => {
    const shared = line(3, { type: "build", key: "id:shared" });
    const build = leg(
      [line(0, { type: "build" }), shared, line(5, { type: "build" })],
      2,
    );
    const predeploy = leg([{ ...shared, type: "predeploy" }]);
    const app = leg([line(1), line(4), line(6)], 1);
    const { lines } = await readLogsForward([build, predeploy, app]);
    expect(lines.map((l) => l.message)).toEqual([
      "line 0",
      "line 1",
      "line 3",
      "line 4",
      "line 5",
      "line 6",
    ]);
  });

  // Both reads of a pre-deploy line answer one id and no instance, as
  // TestAPreDeployLineIsOneRecordInTheStoreAndInItsPod pins them in bex-api:
  // a deploy's file wrote each of its migration's lines twice
  // (w3-routine/287).
  it("writes a pre-deploy line once, read from the store and from its pod", async () => {
    const timestamp = "2026-10-04T02:54:41.610280087Z";
    const read = (type: string) =>
      toLogLine({
        __typename: "LogEntry",
        id: `srv-db0ruak48ccs739jikeg-${timestamp}-cb419ccb`,
        resource: "srv-db0ruak48ccs739jikeg",
        timestamp,
        message: "QA_R83_PREDEPLOY_FAILURE",
        type,
        instance: "",
        level: "info",
        method: "",
        statusCode: "",
        host: "",
        path: "",
      });
    const start = "2026-10-04T02:54:00.000Z";
    const { lines } = await readLogsForward([
      { ...leg([read("build")]), start },
      { ...leg([read("predeploy")]), start },
    ]);
    expect(logDownloadText(lines)).toBe(
      `${timestamp} QA_R83_PREDEPLOY_FAILURE`,
    );
  });

  it("stops at Render's 200,000 lines, read in its 200 pages of 1,000, and says lines were left", async () => {
    const all = Array.from({ length: LOG_DOWNLOAD_MAX_LINES + 50 }, (_, n) =>
      line(n),
    );
    const app = leg(all, LOG_DOWNLOAD_PAGE_SIZE);
    const { lines, truncated } = await readLogsForward([app]);
    expect(LOG_DOWNLOAD_PAGE_SIZE).toBe(1_000);
    expect(LOG_DOWNLOAD_MAX_LINES).toBe(200_000);
    expect(truncated).toBe(true);
    expect(lines).toHaveLength(200_000);
    expect(lines.at(-1)).toBe(all[199_999]);
    // The server's hasMore says lines were left: no 201st page is read.
    expect(app.read).toHaveBeenCalledTimes(200);
  });

  it("says lines were left when the cap falls inside a page", async () => {
    const all = Array.from({ length: 30 }, (_, n) => line(n));
    const app = leg(all, 7);
    const { lines, truncated } = await readLogsForward([app], 20);
    expect(truncated).toBe(true);
    expect(lines).toEqual(all.slice(0, 20));
    expect(app.read).toHaveBeenCalledTimes(3);
  });

  it("is not truncated by a copy of a line it already kept", async () => {
    const shared = line(2, { type: "build", key: "id:shared" });
    const build = leg([
      line(0, { type: "build" }),
      line(1, { type: "build" }),
      shared,
    ]);
    const predeploy = leg([{ ...shared, type: "predeploy" }]);
    const { lines, truncated } = await readLogsForward([build, predeploy], 3);
    expect(truncated).toBe(false);
    expect(lines.map((l) => l.message)).toEqual(["line 0", "line 1", "line 2"]);
  });

  it("is not truncated when the window holds exactly the cap", async () => {
    const all = Array.from({ length: 30 }, (_, n) => line(n));
    const { lines, truncated } = await readLogsForward([leg(all, 7)], 30);
    expect(truncated).toBe(false);
    expect(lines).toHaveLength(30);
  });

  it("reads nothing more from a leg whose cursor does not move", async () => {
    const read = vi.fn(async (startTime: string) => ({
      lines: [line(0)],
      hasMore: true,
      nextStartTime: startTime,
    }));
    const start = new Date(T0).toISOString();
    const { lines } = await readLogsForward([{ start, read }]);
    expect(read).toHaveBeenCalledTimes(1);
    expect(lines).toHaveLength(1);
  });

  it("fails when a page read fails", async () => {
    const read = vi.fn(async () => {
      throw new Error("store down");
    });
    await expect(
      readLogsForward([{ start: new Date(T0).toISOString(), read }]),
    ).rejects.toThrow("store down");
  });
});

describe("logDownloadText", () => {
  it("writes each line's timestamp and what Copy log line writes", () => {
    const request = line(1, {
      type: "request",
      method: "GET",
      statusCode: "200",
      host: "web.example.com",
      path: "/health",
      message: "ok",
    });
    const message = "\u001b[32mgreen\u001b[0m";
    const styled = line(2, { message, spans: parseAnsi(message) });
    expect(logDownloadText([request, styled])).toBe(
      [
        `${request.timestamp} GET 200 web.example.com/health ok`,
        `${styled.timestamp} green`,
      ].join("\n"),
    );
  });
});
