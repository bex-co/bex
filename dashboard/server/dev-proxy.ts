import type { IncomingMessage, ServerResponse } from "node:http";
import type { Plugin } from "vite";

// Cap proxied request bodies (codex-security round-6 #15): these dev tunnels
// forward credentials and buffer the whole body in memory, so an unbounded
// read would let anything that can reach the predictable dev port exhaust the
// dev-server process. 2 MiB matches bex-api's own BEX_MAX_BODY_BYTES default.
const MAX_PROXY_BODY_BYTES = 2 * 1024 * 1024;

class BodyTooLargeError extends Error {
  constructor() {
    super(`request body exceeds ${MAX_PROXY_BODY_BYTES} bytes`);
  }
}

function readBody(req: IncomingMessage): Promise<Buffer> {
  return new Promise((resolve, reject) => {
    const declared = Number(req.headers["content-length"]);
    if (Number.isFinite(declared) && declared > MAX_PROXY_BODY_BYTES) {
      reject(new BodyTooLargeError());
      req.destroy();
      return;
    }
    const chunks: Buffer[] = [];
    let total = 0;
    req.on("data", (c: Buffer) => {
      total += c.length;
      if (total > MAX_PROXY_BODY_BYTES) {
        reject(new BodyTooLargeError());
        req.destroy();
        return;
      }
      chunks.push(c);
    });
    req.on("end", () => resolve(Buffer.concat(chunks)));
    req.on("error", reject);
  });
}

/**
 * The path and query a request asks for, normalized as `fetch` will normalize
 * them, so the prefix a proxy matches is the one its upstream receives. Null
 * when the request line carries no path.
 */
function requestPath(req: IncomingMessage): string | null {
  const base = "http://localhost";
  if (!req.url?.startsWith("/") || !URL.canParse(base + req.url)) return null;
  const { pathname, search } = new URL(base + req.url);
  return pathname + search;
}

/**
 * True when the request comes from a page this dev server served, or from no
 * page at all: a navigation, a same-origin GET and curl send no `Origin`. Both
 * host and port must match.
 */
function isSameOrigin(req: IncomingMessage): boolean {
  const { origin, host } = req.headers;
  if (origin === undefined) return true;
  return URL.canParse(origin) && new URL(origin).host === host?.toLowerCase();
}

function answerText(
  res: ServerResponse,
  status: number,
  message: string,
): void {
  res.statusCode = status;
  res.setHeader("content-type", "text/plain; charset=utf-8");
  res.setHeader("x-content-type-options", "nosniff");
  res.end(message);
}

function refuseOrigin(res: ServerResponse, proxy: string): void {
  answerText(
    res,
    403,
    `${proxy}: the request's Origin is not this dev server's`,
  );
}

function answerFailure(res: ServerResponse, proxy: string, err: unknown): void {
  // Part of the upstream's answer is out already, so only a cut says it failed.
  if (res.headersSent) {
    res.destroy();
    return;
  }
  const status = err instanceof BodyTooLargeError ? 413 : 502;
  answerText(res, status, `${proxy}: ${String(err)}`);
}

// host/connection are per-hop; undici sets its own content-length and
// negotiates (and decompresses) encoding. Origin and Sec-Fetch-* describe the
// page's relation to this dev server, which isSameOrigin has already checked;
// bex-api would judge them against its own origin and refuse a cookie write
// from a LAN-address page, which sends no Sec-Fetch-Site (ADR012 §5).
const UNFORWARDED_HEADERS = [
  "host",
  "connection",
  "content-length",
  "accept-encoding",
  "origin",
];

function forwardedHeaders(req: IncomingMessage): Record<string, string> {
  const headers: Record<string, string> = {};
  for (const [k, v] of Object.entries(req.headers)) {
    if (
      typeof v !== "string" ||
      UNFORWARDED_HEADERS.includes(k) ||
      k.startsWith("sec-fetch-")
    )
      continue;
    headers[k] = v;
  }
  return headers;
}

function rewriteKratosURL(raw: string, target: URL, publicURL: URL): string {
  try {
    const url = new URL(raw);
    // Kratos's own URLs, under the target's path: production's Kratos is
    // https://dashboard.bex.co/kratos, whose origin also serves the
    // dashboard's pages, which stay as they are.
    const targetPath = target.pathname.replace(/\/$/, "");
    if (
      url.origin === target.origin &&
      (url.pathname === targetPath || url.pathname.startsWith(`${targetPath}/`))
    ) {
      const publicPath = publicURL.pathname.replace(/\/$/, "");
      const path = url.pathname.slice(targetPath.length);
      return `${publicURL.origin}${publicPath}${path}${url.search}${url.hash}`;
    }

    // Each dev-N Kratos is configured with its own localhost dashboard port.
    // When this checkout intentionally runs on another localhost port, keep
    // Kratos's browser UI redirects on the current dashboard origin too.
    const loopback = (host: string) =>
      host === "localhost" || host === "127.0.0.1" || host === "[::1]";
    const dashboardPath =
      url.pathname === "/" ||
      url.pathname === "/settings" ||
      url.pathname.startsWith("/auth/");
    if (loopback(target.hostname) && loopback(url.hostname) && dashboardPath) {
      return `${publicURL.origin}${url.pathname}${url.search}${url.hash}`;
    }
  } catch {
    // Non-URL strings in a flow body pass through untouched.
  }
  return raw;
}

function rewriteKratosJSON(
  value: unknown,
  target: URL,
  publicURL: URL,
): unknown {
  if (typeof value === "string") {
    return rewriteKratosURL(value, target, publicURL);
  }
  if (Array.isArray(value)) {
    return value.map((item) => rewriteKratosJSON(item, target, publicURL));
  }
  if (value && typeof value === "object") {
    return Object.fromEntries(
      Object.entries(value).map(([key, item]) => [
        key,
        rewriteKratosJSON(item, target, publicURL),
      ]),
    );
  }
  return value;
}

/**
 * Dev-only same-origin tunnel to the prod Kratos (README "Local dev against
 * prod"): a localhost page can't call https://dashboard.bex.co/kratos
 * directly — Kratos answers no other origin (no CORS), and its cookies are
 * that host's own. Tunneling Kratos under the dev server's own origin makes
 * every call same-origin; Set-Cookie rewriting drops any `Domain` (stored
 * host-only for localhost) and `Secure` (page is plain http), except on a
 * `__Host-` or `__Secure-` cookie, which the browser refuses without
 * `Secure`: Chrome and Firefox keep a Secure cookie from http://localhost.
 * Opt in with:
 *
 *   VITE_KRATOS_PUBLIC_URL=http://localhost:5173/kratos yarn dev
 *
 * A hand-rolled middleware rather than Vite's `server.proxy`: the nitro/
 * TanStack Start dev middleware registers ahead of Vite's built-in proxy
 * and swallows every request, so this must be a plugin that comes before
 * nitro in the plugins array.
 */
export function kratosDevProxy(
  target = "https://dashboard.bex.co/kratos",
  publicBase = "http://localhost:5173/kratos",
): Plugin {
  const targetURL = new URL(target);
  const publicURL = new URL(publicBase);

  return {
    name: "bex:kratos-dev-proxy",
    apply: "serve",
    configureServer(server) {
      server.middlewares.use((req, res, next) => {
        const path = requestPath(req);
        if (!path?.startsWith("/kratos/")) return next();
        if (!isSameOrigin(req)) return refuseOrigin(res, "kratos-dev-proxy");
        const url = target + path.slice("/kratos".length);
        void (async () => {
          const upstream = await fetch(url, {
            method: req.method,
            headers: forwardedHeaders(req),
            body:
              req.method === "GET" || req.method === "HEAD"
                ? undefined
                : await readBody(req),
            redirect: "manual", // Kratos 303s must reach the browser, not be followed here
          });
          res.statusCode = upstream.status;
          upstream.headers.forEach((v, k) => {
            if (
              [
                "content-encoding",
                "content-length",
                "transfer-encoding",
                "set-cookie",
              ].includes(k)
            )
              return;
            res.setHeader(
              k,
              k === "location" ? rewriteKratosURL(v, targetURL, publicURL) : v,
            );
          });
          const cookies = upstream.headers.getSetCookie();
          if (cookies.length) {
            res.setHeader(
              "set-cookie",
              cookies.map((c) => {
                const hostOnly = c.replace(/;\s*domain=[^;]*/gi, "");
                return /^__(Host|Secure)-/.test(hostOnly)
                  ? hostOnly
                  : hostOnly.replace(/;\s*secure/gi, "");
              }),
            );
          }
          const body = Buffer.from(await upstream.arrayBuffer());
          if (
            upstream.headers.get("content-type")?.includes("application/json")
          ) {
            try {
              const json: unknown = JSON.parse(body.toString("utf8"));
              res.end(
                JSON.stringify(rewriteKratosJSON(json, targetURL, publicURL)),
              );
              return;
            } catch {
              // Preserve an upstream body that only claimed to be JSON.
            }
          }
          res.end(body);
        })().catch((err: unknown) => {
          answerFailure(res, "kratos-dev-proxy", err);
        });
      });
    },
  };
}

/**
 * Dev-only same-origin tunnel to bex-api (the API counterpart of
 * {@link kratosDevProxy}). A localhost page can't call `api.bex.co/graphql`
 * directly — prod CORS only allows `dashboard.bex.co`, and the session
 * cookie is host-only on localhost (rewritten by the Kratos proxy on login), so a
 * cross-site call would be blocked and send no credential. Tunnelling `/graphql`
 * and `/v1/*` under the dev server's own origin makes the call same-site: the
 * browser attaches the localhost session cookie, which this forwards to bex-api
 * (auth.go hands the cookies to Kratos, which names the session). The `/v1/*`
 * path also carries the live-log SSE stream, so response bodies must be streamed
 * instead of buffered. A redirect goes to the browser, as from bex-api itself: an
 * agent session's attachment opens from storage, never from this origin (ADR095
 * D7). Opt in with:
 *
 *   VITE_API_URL=http://localhost:5173/graphql yarn dev
 *
 * Same middleware-before-nitro requirement as the Kratos proxy.
 */
export function apiDevProxy(target = "https://api.bex.co/graphql"): Plugin {
  return {
    name: "bex:api-dev-proxy",
    apply: "serve",
    configureServer(server) {
      server.middlewares.use((req, res, next) => {
        const path = requestPath(req);
        if (path !== "/graphql" && !path?.startsWith("/v1/")) return next();
        if (!isSameOrigin(req)) return refuseOrigin(res, "api-dev-proxy");
        void (async () => {
          const abort = new AbortController();
          res.once("close", () => abort.abort());
          const url =
            path === "/graphql" ? target : new URL(target).origin + path;
          const upstream = await fetch(url, {
            method: req.method,
            headers: forwardedHeaders(req),
            signal: abort.signal,
            redirect: "manual",
            body:
              req.method === "GET" || req.method === "HEAD"
                ? undefined
                : await readBody(req),
          });
          res.statusCode = upstream.status;
          upstream.headers.forEach((v, k) => {
            if (
              [
                "content-encoding",
                "content-length",
                "transfer-encoding",
              ].includes(k)
            )
              return;
            res.setHeader(k, v);
          });
          if (!upstream.body) {
            res.end();
            return;
          }
          const reader = upstream.body.getReader();
          try {
            while (true) {
              const { done, value } = await reader.read();
              if (done) break;
              if (!res.write(Buffer.from(value))) {
                await new Promise<void>((resolve) =>
                  res.once("drain", resolve),
                );
              }
            }
          } finally {
            reader.releaseLock();
          }
          res.end();
        })().catch((err: unknown) => {
          answerFailure(res, "api-dev-proxy", err);
        });
      });
    },
  };
}
