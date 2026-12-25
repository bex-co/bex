import { beforeEach, expect, it } from "vitest";
import {
  receiveClientError,
  resetClientErrorLimitForTests,
} from "../client-errors";

let written: string[];
const out = { write: (chunk: string) => void written.push(chunk) };
const lines = () => written.map((line) => JSON.parse(line));

async function post(body: unknown, now = 0): Promise<number> {
  const request = new Request("https://d.test/api/client-errors", {
    method: "POST",
    body: typeof body === "string" ? body : JSON.stringify(body),
  });
  return (await receiveClientError(request, out, now)).status;
}

const crash = {
  kind: "route",
  name: "TypeError",
  route: "/services/$serviceId/logs",
  at: "logs-1a2b3c4d.js:1:234",
};

beforeEach(() => {
  written = [];
  resetClientErrorLimitForTests();
});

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

it("writes thirty lines a minute, then says once that it dropped some", async () => {
  for (let i = 0; i < 50; i++) await post(crash, 1_000);
  expect(written).toHaveLength(31);
  expect(lines().at(-1).msg).toMatch(/over the limit/);
  await post(crash, 61_000);
  expect(written).toHaveLength(32);
});
