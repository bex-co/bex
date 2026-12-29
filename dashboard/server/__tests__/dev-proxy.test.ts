// @vitest-environment node
import {
  createServer,
  request,
  type IncomingHttpHeaders,
  type IncomingMessage,
  type RequestListener,
  type Server,
  type ServerResponse,
} from "node:http";
import type { AddressInfo } from "node:net";
import type { Plugin } from "vite";
import { afterAll, beforeAll, beforeEach, describe, expect, it } from "vitest";

import { apiDevProxy, kratosDevProxy } from "../dev-proxy";

interface Answer {
  status: number;
  headers: IncomingHttpHeaders;
  body: string;
}

type Middleware = (
  req: IncomingMessage,
  res: ServerResponse,
  next: () => void,
) => void;

const STORAGE_URL = "https://storage.example.test/file?signature=1";

const servers: Server[] = [];
let received: Array<{ method: string; url: string; cookie?: string }> = [];
let receivedHeaders: IncomingHttpHeaders[] = [];
let upstream: string;
let dev: number;
let deadUpstream: number;

async function listen(handler: RequestListener): Promise<number> {
  const server = createServer(handler);
  servers.push(server);
  await new Promise<void>((resolve) =>
    server.listen(0, "127.0.0.1", () => resolve()),
  );
  return (server.address() as AddressInfo).port;
}

function middlewareOf(plugin: Plugin): Middleware {
  let middleware: Middleware | undefined;
  (plugin.configureServer as (server: unknown) => void)({
    middlewares: { use: (fn: Middleware) => (middleware = fn) },
  });
  if (!middleware) throw new Error("the plugin registered no middleware");
  return middleware;
}

/** A dev server with both proxies ahead of the app, which answers "app". */
function devServer(kratosTarget: string, apiTarget: string): Promise<number> {
  const kratos = middlewareOf(kratosDevProxy(kratosTarget));
  const api = middlewareOf(apiDevProxy(apiTarget));
  return listen((req, res) =>
    kratos(req, res, () => api(req, res, () => res.end("app"))),
  );
}

/** Sends `path` as written: `fetch` would normalize it first. */
function send(
  port: number,
  path: string,
  headers: Record<string, string> = {},
  method = "POST",
): Promise<Answer> {
  return new Promise((resolve, reject) => {
    const req = request(
      { host: "127.0.0.1", port, path, method, headers },
      (res) => {
        let body = "";
        res.setEncoding("utf8");
        res.on("data", (chunk: string) => (body += chunk));
        res.on("end", () =>
          resolve({ status: res.statusCode ?? 0, headers: res.headers, body }),
        );
      },
    );
    req.on("error", reject);
    req.end(method === "POST" ? "{}" : undefined);
  });
}

beforeAll(async () => {
  const port = await listen((req, res) => {
    received.push({
      method: req.method ?? "",
      url: req.url ?? "",
      cookie: req.headers.cookie,
    });
    receivedHeaders.push(req.headers);
    res.setHeader("content-type", "application/json");
    if (req.url === "/v1/moved") res.writeHead(302, { location: STORAGE_URL });
    res.end('{"ok":true}');
  });
  upstream = `http://127.0.0.1:${port}`;
  dev = await devServer(upstream, `${upstream}/graphql`);

  const closedPort = await listen(() => {});
  await new Promise((resolve) => servers.pop()?.close(resolve));
  deadUpstream = await devServer(
    `http://127.0.0.1:${closedPort}`,
    `http://127.0.0.1:${closedPort}/graphql`,
  );
});

beforeEach(() => {
  received = [];
  receivedHeaders = [];
});

afterAll(() => {
  for (const server of servers) server.close();
});

const PROXIED = [
  ["/graphql", "/graphql"],
  ["/v1/services?limit=1", "/v1/services?limit=1"],
  ["/kratos/sessions/whoami", "/sessions/whoami"],
];

describe.each(PROXIED)("a request for %s", (path, upstreamPath) => {
  it("is forwarded with its cookie from the dev server's own origin", async () => {
    const answer = await send(dev, path, {
      origin: `http://127.0.0.1:${dev}`,
      cookie: "session=1",
    });
    expect(answer.status).toBe(200);
    expect(answer.body).toBe('{"ok":true}');
    expect(received).toEqual([
      { method: "POST", url: upstreamPath, cookie: "session=1" },
    ]);
  });

  it.each([
    ["this machine", () => `http://127.0.0.1:${dev}`, "same-origin"],
    ["a LAN address", () => `http://192.168.1.20:${dev}`, undefined],
  ])(
    "from a page on %s reaches the upstream without the page's Origin and Sec-Fetch-Site",
    async (_name, origin, site) => {
      const page = origin();
      const answer = await send(dev, path, {
        host: new URL(page).host,
        origin: page,
        ...(site && {
          "sec-fetch-site": site,
          "sec-fetch-mode": "cors",
          "sec-fetch-dest": "empty",
        }),
        cookie: "session=1",
      });
      expect(answer.status).toBe(200);
      expect(received).toEqual([
        { method: "POST", url: upstreamPath, cookie: "session=1" },
      ]);
      // Node's fetch adds its own Sec-Fetch-Mode; none of the page's reach
      // the upstream.
      for (const header of ["origin", "sec-fetch-site", "sec-fetch-dest"]) {
        expect(receivedHeaders[0]).not.toHaveProperty(header);
      }
    },
  );

  it("is forwarded without an Origin", async () => {
    expect((await send(dev, path, {}, "GET")).status).toBe(200);
    expect(received).toMatchObject([{ method: "GET", url: upstreamPath }]);
  });

  it.each([
    ["another port of the same host", () => `http://127.0.0.1:${dev + 1}`],
    ["the same host's default port", () => "http://127.0.0.1"],
    ["another name for this machine", () => `http://localhost:${dev}`],
    ["another site", () => "https://example.com"],
    ["an opaque origin", () => "null"],
  ])("is refused from %s", async (_name, origin) => {
    const answer = await send(dev, path, {
      origin: origin(),
      "content-type": "text/plain",
    });
    expect(answer.status).toBe(403);
    expect(answer.headers["content-type"]).toBe("text/plain; charset=utf-8");
    expect(answer.headers["x-content-type-options"]).toBe("nosniff");
    expect(received).toEqual([]);
  });

  it("answers an unreachable upstream with plain text", async () => {
    const answer = await send(deadUpstream, path);
    expect(answer.status).toBe(502);
    expect(answer.headers["content-type"]).toBe("text/plain; charset=utf-8");
    expect(answer.headers["x-content-type-options"]).toBe("nosniff");
  });
});

it("hands the API's redirect to the browser instead of following it", async () => {
  const answer = await send(dev, "/v1/moved", {}, "GET");
  expect(answer.status).toBe(302);
  expect(answer.headers.location).toBe(STORAGE_URL);
});

describe("the path a proxy matches", () => {
  it.each([
    "/v1/../internal",
    "/v1/%2e%2e/internal",
    "/v1/.%2E/internal",
    "/v1/..\\internal",
    "/v1/services/../../internal",
    "/kratos/../internal",
    "/kratos/%2e%2e/internal",
  ])("leaves %s to the app, since it ends outside the prefix", async (path) => {
    expect((await send(dev, path)).body).toBe("app");
    expect(received).toEqual([]);
  });

  it.each([
    ["/v1/a/../services", "/v1/services"],
    ["/v1/a/%2e%2e/services", "/v1/services"],
    ["/kratos/a/../sessions/whoami", "/sessions/whoami"],
    ["/app/../v1/services", "/v1/services"],
  ])("forwards %s as %s", async (path, upstreamPath) => {
    await send(dev, path);
    expect(received.map((r) => r.url)).toEqual([upstreamPath]);
  });

  it("leaves a path that only starts like a prefix to the app", async () => {
    for (const path of ["/v1", "/v10/services", "/kratosx", "//v1/services"]) {
      expect((await send(dev, path)).body).toBe("app");
    }
    expect(received).toEqual([]);
  });
});
