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

it("logs a refusal's directive, origin and route template, never the full address", async () => {
  const report = {
    "document-uri": "https://d.test/services/srv-secret?token=t",
    "effective-directive": "script-src-elem",
    "blocked-uri": "https://cdn.test/a.js?email=a@example.com",
  };
  await post({ "csp-report": report });
  await post({ "csp-report": { ...report, "blocked-uri": "inline" } });
  const path = "/services/$serviceId";
  expect(lines()).toEqual([
    {
      level: "warn",
      msg: "csp_refused script-src-elem https://cdn.test",
      path,
    },
    { level: "warn", msg: "csp_refused script-src-elem inline", path },
  ]);
});

it("names the page by the closest route template, and a page of none by nothing", async () => {
  for (const page of [
    "/",
    "/services/srv-secret/logs?q=a",
    "/build-sources/new",
    "/build-sources/bsr-secret",
    "/team-invite/secretcode",
    "/no/such/page/at/all",
  ]) {
    await post({
      "csp-report": {
        ...refusal["csp-report"],
        "document-uri": `https://d.test${page}`,
      },
    });
  }
  await post(refusal);
  const paths = lines().map((l) => l.path);
  expect(paths.slice(0, 5)).toEqual([
    "/",
    "/services/$serviceId/logs",
    "/build-sources/new",
    "/build-sources/$buildSourceId",
    "/team-invite/$",
  ]);
  expect(paths.slice(5)).toEqual(["/$", undefined]);
  expect(written.join("")).not.toMatch(/secret|such/);
});

it("says when the dashboard's own code was refused, and not when the visitor's browser was", async () => {
  const report = {
    "document-uri": "https://d.test/services/srv-secret",
    "effective-directive": "connect-src",
    "blocked-uri": "https://api.test/v1?token=t",
    "line-number": 1,
    "column-number": 234,
  };
  for (const [fields, from] of [
    [
      { "source-file": "https://d.test/_assets/index-1a2b3c4d.js" },
      " in index-1a2b3c4d.js:1:234",
    ],
    [
      { "source-file": "https://js.stripe.com/v3?x=1" },
      " in https://js.stripe.com",
    ],
    // What the browser puts in the page has the page's address, or none.
    [{ "source-file": "https://d.test/services/srv-secret" }, ""],
    [{ "source-file": "about" }, ""],
    [{}, ""],
    // A forged place is dropped, with the rest of the line kept.
    [{ "source-file": "https://d.test/_assets/a b.js" }, ""],
  ] as const) {
    written = [];
    await post({ "csp-report": { ...report, ...fields } });
    expect(lines()[0].msg).toBe(
      `csp_refused connect-src https://api.test${from}`,
    );
  }
  written = [];
  await post({
    "csp-report": {
      ...report,
      "effective-directive": "script-src-elem",
      "blocked-uri": "https://d.test/cdn-cgi/scripts/email-decode.min.js",
    },
  });
  expect(lines()[0].msg).toBe(
    "csp_refused script-src-elem https://d.test in document",
  );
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
