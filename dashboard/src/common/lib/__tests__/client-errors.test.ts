import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { CSP_REPORT_PATH } from "../../../../server/security-headers";
import {
  CLIENT_ERRORS_PATH,
  installClientErrorReports,
  reportRouteCrash,
  resetClientErrorsForTests,
} from "../client-errors";

const listeners: Record<string, (event: unknown) => void> = {};
const post = vi.fn(async (_path: string, _init: RequestInit) => new Response());
const reports = () =>
  post.mock.calls.map(([, init]) => JSON.parse(init.body as string));

/** An error thrown from `file`, whose message quotes something private. */
function thrown(file: string, message = "no service eden for a@example.com") {
  const error = new TypeError(message);
  error.stack = `TypeError: ${message}\n    at x (https://d.test${file}:1:234)`;
  return error;
}

beforeEach(() => {
  resetClientErrorsForTests();
  post.mockClear();
  vi.stubGlobal("fetch", post);
  installClientErrorReports(
    { state: { matches: [{ fullPath: "/services/$serviceId/logs" }] } },
    {
      addEventListener: (type: string, listener: unknown) => {
        listeners[type] = listener as (event: unknown) => void;
      },
    } as never,
  );
});
afterEach(() => vi.unstubAllGlobals());

it("the content security policy reports to the same endpoint", () => {
  expect(CSP_REPORT_PATH).toBe(CLIENT_ERRORS_PATH);
});

it("reports an uncaught error by class, place and route, never its message", () => {
  listeners.error({ error: thrown("/_assets/logs-1a2b3c4d.js") });
  expect(reports()).toEqual([
    {
      kind: "script",
      name: "TypeError",
      route: "/services/$serviceId/logs",
      at: "logs-1a2b3c4d.js:1:234",
    },
  ]);
});

/** React's production error, in react-dom's own format. */
function reactError(code: number, ...args: string[]) {
  const list = args.map((arg) => `args[]=${encodeURIComponent(arg)}`).join("&");
  const error = thrown(
    "/_assets/vendor-react-1a2b3c4d.js",
    `Minified React error #${code}; visit https://react.dev/errors/${code}${list && `?${list}`} for the full message or use the non-minified dev environment for full errors and additional helpful warnings.`,
  );
  error.name = "Error";
  return error;
}

it("names React's code, a mismatch's kind and nothing else of its arguments", () => {
  for (const error of [
    reactError(418, "text", ""),
    reactError(418, "HTML", ""),
    reactError(418, "eden", ""),
    reactError(31, "object with keys {text}", ""),
    reactError(520),
  ]) {
    listeners.error({ error });
  }
  expect(reports().map((r) => [r.kind, r.name])).toEqual([
    ["script", "React418text"],
    ["script", "React418HTML"],
    ["script", "React418"],
    ["script", "React31"],
    ["script", "React520"],
  ]);
});

it("tells a chunk that would not load apart", () => {
  listeners.unhandledrejection({
    reason: new TypeError(
      "Failed to fetch dynamically imported module: https://d.test/_assets/a.js",
    ),
  });
  expect(reports()).toMatchObject([{ kind: "chunk", name: "TypeError" }]);
});

it("says nothing about code that is not the dashboard's", () => {
  listeners.error({ error: thrown("/extension/content.js") });
  listeners.error({ error: undefined });
  listeners.unhandledrejection({ reason: { message: "cancelled" } });
  expect(post).not.toHaveBeenCalled();
});

it("reports the error screen once per error, and ten errors a page", () => {
  reportRouteCrash(thrown("/_assets/a-1a2b3c4d.js"));
  reportRouteCrash(thrown("/_assets/a-1a2b3c4d.js"));
  expect(reports()).toMatchObject([{ kind: "route" }]);
  for (let i = 0; i < 20; i++) {
    reportRouteCrash(thrown(`/_assets/b${i}-1a2b3c4d.js`));
  }
  expect(post).toHaveBeenCalledTimes(10);
});
