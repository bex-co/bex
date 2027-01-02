import { afterEach, beforeEach, expect, it, vi } from "vitest";
import {
  buildSecurityHeaders,
  withScriptNonce,
} from "../../../../server/security-headers";
import {
  receiveClientError,
  resetClientErrorLimitForTests,
} from "../client-errors";

let written: string[];
const out = { write: (chunk: string) => void written.push(chunk) };
const lines = () => written.map((line) => JSON.parse(line));

async function post(body: unknown, client?: string): Promise<number> {
  const request = new Request("https://d.test/api/client-errors", {
    method: "POST",
    headers: client === undefined ? {} : { "True-Client-IP": client },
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

/** The policy a page of production has, as a browser's report repeats it. */
function productionPolicy(): string {
  vi.stubEnv("NODE_ENV", "production");
  const auth = "https://auth.d.test";
  const headers = buildSecurityHeaders(auth, auth, undefined, {
    apiURL: "https://api.d.test/graphql",
    googleAnalytics: true,
  });
  vi.unstubAllEnvs();
  return withScriptNonce(headers["Content-Security-Policy"], "bm9uY2U=");
}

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
      {
        "source-file": "https://js.stripe.com/v3?x=1",
        "original-policy": productionPolicy(),
      },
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

it.each([
  ["https://js.stripe.com/v3", " in https://js.stripe.com"],
  [
    "https://www.googletagmanager.com/gtag/js?id=G-1",
    " in https://www.googletagmanager.com",
  ],
  ["https://cdn.test/inject.js", ""],
  // Named by the policy, but not as a source of scripts.
  ["https://api.stripe.com/a.js", ""],
  // Hosts that only look like one it names.
  ["https://js.stripe.com.cdn.test/v3", ""],
  ["https://notjs.stripe.com/v3", ""],
  ["https://notgoogletagmanager.com/gtag/js", ""],
  ["https://googletagmanager.com/gtag/js", ""],
  ["http://js.stripe.com/v3", ""],
  ["https://js.stripe.com:8443/v3", ""],
])(
  "names another party's script only when the policy's script-src does: %s",
  async (source, from) => {
    const report = {
      "document-uri": "https://d.test/services/srv-secret",
      "effective-directive": "connect-src",
      "blocked-uri": "https://api.test/v1",
      "source-file": source,
      "original-policy": productionPolicy(),
    };
    await post({ "csp-report": report });
    // Nor is what it asked of the dashboard's own origin the page's.
    await post({
      "csp-report": { ...report, "blocked-uri": "https://d.test/a" },
    });
    expect(lines().map((l) => l.msg)).toEqual([
      `csp_refused connect-src https://api.test${from}`,
      `csp_refused connect-src https://d.test${from}`,
    ]);
  },
);

it("names no other party's script when the report has no policy to check", async () => {
  for (const policy of [undefined, 1, "", "default-src https://cdn.test"]) {
    await post({
      "csp-report": {
        "document-uri": "https://d.test/",
        "effective-directive": "connect-src",
        "blocked-uri": "https://api.test/v1",
        "source-file": "https://cdn.test/a.js",
        "original-policy": policy,
      },
    });
  }
  expect(new Set(lines().map((l) => l.msg))).toEqual(
    new Set(["csp_refused connect-src https://api.test"]),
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

/** `count` reports, no two from one client. */
async function postFromMany(body: unknown, count: number): Promise<void> {
  for (let i = 0; i < count; i++) await post(body, `192.0.2.${i}`);
}

it.each([
  ["client_error", crash],
  ["csp_refused", refusal],
])(
  "writes thirty %s lines a minute, then how many it dropped",
  async (kind, report) => {
    await postFromMany(report, 50);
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
  await postFromMany(refusal, 31);
  await post(crash);
  expect(lines().at(-1).msg).toMatch(/^client_error route TypeError/);
  vi.advanceTimersByTime(60_000);
  await postFromMany(crash, 31);
  await post(refusal);
  expect(lines().at(-1).msg).toBe("csp_refused script-src eval");
});

const chunkError = { ...crash, kind: "chunk" };
const ownRefusal = {
  "csp-report": {
    ...refusal["csp-report"],
    "document-uri": "https://d.test/",
    "source-file": "https://d.test/_assets/index-1a2b3c4d.js",
  },
};

const at = "at logs-1a2b3c4d.js:1:234";
const byBrowser = "csp_refused script-src eval";
const byDashboard = `${byBrowser} in index-1a2b3c4d.js:0:0`;

// An alert counts the crashes but not the chunk errors, and the dashboard's own
// refusals but not the others.
it.each([
  [
    "a crash",
    "chunk errors",
    crash,
    chunkError,
    `client_error route TypeError ${at}`,
  ],
  [
    "a chunk error",
    "crashes",
    chunkError,
    crash,
    `client_error chunk TypeError ${at}`,
  ],
  ["a refusal of its own", "other refusals", ownRefusal, refusal, byDashboard],
  ["another refusal", "refusals of its own", refusal, ownRefusal, byBrowser],
])("still logs %s in a minute full of %s", async (...row) => {
  const [, , report, flood, msg] = row;
  for (const client of ["192.0.2.1", "192.0.2.2", "192.0.2.3"]) {
    for (let i = 0; i < 40; i++) await post(flood, client);
  }
  expect(written).toHaveLength(30);
  await post(report, "192.0.2.4");
  expect(written).toHaveLength(31);
  expect(lines().at(-1).msg).toBe(msg);
  vi.advanceTimersByTime(60_000);
  expect(lines().at(-1).msg).toBe(
    `${msg.split(" ")[0]} reports over the limit dropped: 90`,
  );
});

it("writes ten lines a minute of each type for one client, and leaves the rest to others", async () => {
  for (let i = 0; i < 200; i++) await post(crash, "192.0.2.1");
  expect(written).toHaveLength(10);
  await post({ ...crash, name: "RangeError" }, "192.0.2.2");
  expect(lines().at(-1).msg).toMatch(/^client_error route RangeError/);
  await post(refusal, "192.0.2.1");
  expect(lines().at(-1).msg).toBe("csp_refused script-src eval");
  vi.advanceTimersByTime(60_000);
  expect(lines().at(-1).msg).toBe(
    "client_error reports over the limit dropped: 190",
  );
  await post(crash, "192.0.2.1");
  expect(lines().at(-1).msg).toMatch(/^client_error route TypeError/);
  expect(written.join("")).not.toContain("192.0.2");
});

it("counts the reports that name no client as one client's", async () => {
  for (let i = 0; i < 11; i++) await post(crash);
  expect(written).toHaveLength(10);
});

it.each([
  ["2001:db8:1:2::1", "2001:db8:1:2:a:b:c:d", "2001:db8:1:3::1"],
  // The /64's own zeros are in what `::` stands for.
  ["2001:db8::1", "2001:db8::a:b:c:d", "2001:db8:0:1::1"],
  ["2001:db8::1:2:3:4:5", "2001:db8:0:1::9", "2001:db8::2:2:3:4:5"],
])(
  "counts %s and %s, of one IPv6 /64, as one client, and %s as another",
  async (address, neighbor, other) => {
    for (let i = 0; i < 10; i++) await post(crash, address);
    await post(crash, neighbor);
    expect(written).toHaveLength(10);
    await post(crash, other);
    expect(written).toHaveLength(11);
    expect(written.join("")).not.toContain("2001:db8");
  },
);
