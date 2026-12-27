import { afterEach, beforeEach, expect, it, vi } from "vitest";
import {
  receiveClientError,
  resetClientErrorLimitForTests,
} from "../client-errors";

let written: string[];
const out = { write: (chunk: string) => void written.push(chunk) };
const lines = () => written.map((line) => JSON.parse(line));

async function post(body: unknown): Promise<number> {
  const request = new Request("https://d.test/api/client-errors", {
    method: "POST",
    body: typeof body === "string" ? body : JSON.stringify(body),
  });
  return (await receiveClientError(request, out)).status;
}

const crash = {
  kind: "route",
  name: "TypeError",
  route: "/services/$serviceId/logs",
  at: "logs-1a2b3c4d.js:1:234",
};

const refusal = {
  "csp-report": { "effective-directive": "script-src", "blocked-uri": "eval" },
};

beforeEach(() => {
  written = [];
  resetClientErrorLimitForTests();
  vi.useFakeTimers({ toFake: ["setTimeout"] });
});

afterEach(() => void vi.useRealTimers());

it("logs a crash as one warning", async () => {
  expect(await post(crash)).toBe(204);
  expect(lines()).toEqual([
    {
      level: "warn",
      msg: "client_error route TypeError at logs-1a2b3c4d.js:1:234",
      path: "/services/$serviceId/logs",
    },
  ]);
});

const appCrash = {
  kind: "script",
  name: "RangeError",
  fn: "openDeploy",
  route: "/services/$serviceId",
  at: "index.android.bundle:1:12345678",
  platform: "android",
  version: "0.3.1",
};

it("logs the mobile app's crash with its function, platform and version", async () => {
  await post(appCrash);
  await post({ ...appCrash, at: "main.jsbundle:1:2345", platform: "ios" });
  expect(lines()).toEqual([
    {
      level: "warn",
      msg: "client_error script RangeError in openDeploy at index.android.bundle:1:12345678 on android 0.3.1",
      path: "/services/$serviceId",
    },
    {
      level: "warn",
      msg: "client_error script RangeError in openDeploy at main.jsbundle:1:2345 on ios 0.3.1",
      path: "/services/$serviceId",
    },
  ]);
});

it("drops a bad optional field of the app's crash and keeps the line", async () => {
  const container =
    "/var/containers/Bundle/Application/0F1E2D3C-0000-4000-8000-000000000000/bex.app/main.jsbundle:1:2345";
  for (const field of [
    { fn: "ada@example.com" },
    { fn: "x".repeat(81) },
    { at: container },
    { at: "index.android.bundle:1:123456789" },
    { platform: "windows" },
    { version: "0.3.1 srv-secret" },
  ]) {
    await post({ ...appCrash, ...field });
  }
  const start = "client_error script RangeError";
  const at = "at index.android.bundle:1:12345678";
  expect(lines().map((l) => l.msg)).toEqual([
    `${start} ${at} on android 0.3.1`,
    `${start} ${at} on android 0.3.1`,
    `${start} in openDeploy on android 0.3.1`,
    `${start} in openDeploy on android 0.3.1`,
    `${start} in openDeploy ${at} on 0.3.1`,
    `${start} in openDeploy ${at} on android`,
  ]);
});

it("logs a refusal's directive and origin, never the page or the full address", async () => {
  const report = {
    "document-uri": "https://d.test/services/srv-secret?token=t",
    "effective-directive": "script-src-elem",
    "blocked-uri": "https://cdn.test/a.js?email=a@example.com",
  };
  await post({ "csp-report": report });
  await post({ "csp-report": { ...report, "blocked-uri": "inline" } });
  expect(lines()).toEqual([
    { level: "warn", msg: "csp_refused script-src-elem https://cdn.test" },
    { level: "warn", msg: "csp_refused script-src-elem inline" },
  ]);
});

it("drops what a browser extension injected", async () => {
  const report = { "effective-directive": "script-src", "blocked-uri": "eval" };
  await post({
    "csp-report": { ...report, "source-file": "chrome-extension" },
  });
  await post({
    "csp-report": { ...report, "blocked-uri": "moz-extension://a/b.js" },
  });
  expect(written).toEqual([]);
});

it("writes nothing a stranger made up", async () => {
  for (const field of [
    { kind: "x" },
    { name: 'a","level":"error' },
    { route: "/a b\n{}" },
    { route: "https://x.test" },
  ]) {
    expect(await post({ ...crash, ...field })).toBe(204);
  }
  await post({ ...crash, at: "call me on 555" });
  expect(lines().map((l) => l.msg)).toEqual(["client_error route TypeError"]);
  expect(await post("not json")).toBe(400);
  expect(await post("[]")).toBe(400);
  expect(await post({ ...crash, name: "x".repeat(9_000) })).toBe(413);
});

it.each([
  ["client_error", crash],
  ["csp_refused", refusal],
])(
  "writes thirty %s lines a minute, then how many it dropped",
  async (kind, report) => {
    for (let i = 0; i < 50; i++) await post(report);
    expect(written).toHaveLength(30);
    vi.advanceTimersByTime(60_000);
    expect(written).toHaveLength(31);
    expect(lines().at(-1)).toEqual({
      level: "warn",
      msg: `${kind} reports over the limit dropped: 20`,
    });
    await post(report);
    expect(written).toHaveLength(32);
    vi.advanceTimersByTime(60_000);
    expect(written).toHaveLength(32);
  },
);

it("still logs a crash in a minute full of policy refusals, and the reverse", async () => {
  for (let i = 0; i < 31; i++) await post(refusal);
  await post(crash);
  expect(lines().at(-1).msg).toMatch(/^client_error route TypeError/);
  vi.advanceTimersByTime(60_000);
  for (let i = 0; i < 31; i++) await post(crash);
  await post(refusal);
  expect(lines().at(-1).msg).toBe("csp_refused script-src eval");
});
