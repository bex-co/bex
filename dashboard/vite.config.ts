import { defineConfig, loadEnv, type Plugin } from "vite";
import type { IncomingMessage } from "node:http";

import { devtools } from "@tanstack/devtools-vite";
import tsconfigPaths from "vite-tsconfig-paths";

import { tanstackStart } from "@tanstack/react-start/plugin/vite";

import viteReact from "@vitejs/plugin-react";
import tailwindcss from "@tailwindcss/vite";
import { nitro } from "nitro/vite";
import { visualizer } from "rollup-plugin-visualizer";
import { ASSETS_DIR } from "./server/assets-paths";
import {
  buildRouteRules,
  buildSecurityHeaders,
} from "./server/security-headers";
import { gaMeasurementId } from "./src/common/lib/google-analytics";

// Peel stable, rarely-changing vendor libraries into their own chunks so a
// tenant/app source change doesn't invalidate the (large) React/Radix/Apollo
// download in every returning user's cache (w9/m60 t005). React and its
// runtime deps must stay in ONE chunk to avoid a split-init cycle.
function vendorChunk(id: string): string | undefined {
  if (!id.includes("node_modules")) return undefined;
  if (
    /[/\\]node_modules[/\\](react|react-dom|scheduler|use-sync-external-store)[/\\]/.test(
      id,
    )
  ) {
    return "vendor-react";
  }
  if (/[/\\]node_modules[/\\]@radix-ui[/\\]/.test(id)) return "vendor-radix";
  if (/[/\\]node_modules[/\\]@apollo[/\\]/.test(id)) return "vendor-apollo";
  return undefined;
}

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
 * Dev-only same-origin tunnel to the prod Kratos (README "Local dev against
 * prod"): a localhost page can't call auth.bex.co directly — Kratos's
 * CSRF/session cookies are SameSite=Lax on a different site, so the browser
 * would never send them, and prod CORS only allows dashboard.bex.co.
 * Tunneling Kratos under the dev server's own origin makes every call
 * same-site; Set-Cookie rewriting drops `Domain=bex.co` (stored host-only
 * for localhost) and `Secure` (page is plain http). Opt in with:
 *
 *   VITE_KRATOS_PUBLIC_URL=http://localhost:5173/kratos yarn dev
 *
 * A hand-rolled middleware rather than Vite's `server.proxy`: the nitro/
 * TanStack Start dev middleware registers ahead of Vite's built-in proxy
 * and swallows every request, so this must be a plugin that comes before
 * nitro in the plugins array.
 */
function rewriteKratosURL(raw: string, target: URL, publicURL: URL): string {
  try {
    const url = new URL(raw);
    if (url.origin === target.origin) {
      const publicPath = publicURL.pathname.replace(/\/$/, "");
      return `${publicURL.origin}${publicPath}${url.pathname}${url.search}${url.hash}`;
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

function kratosDevProxy(
  target = "https://auth.bex.co",
  publicBase = "http://localhost:5173/kratos",
): Plugin {
  const targetURL = new URL(target);
  const publicURL = new URL(publicBase);

  return {
    name: "bex:kratos-dev-proxy",
    apply: "serve",
    configureServer(server) {
      server.middlewares.use((req, res, next) => {
        if (!req.url?.startsWith("/kratos/")) return next();
        const url = target + req.url.slice("/kratos".length);
        void (async () => {
          const headers: Record<string, string> = {};
          for (const [k, v] of Object.entries(req.headers)) {
            // host/connection are per-hop; undici sets its own
            // content-length and negotiates (and decompresses) encoding.
            if (typeof v !== "string") continue;
            if (
              [
                "host",
                "connection",
                "content-length",
                "accept-encoding",
              ].includes(k)
            )
              continue;
            headers[k] = v;
          }
          const upstream = await fetch(url, {
            method: req.method,
            headers,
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
              cookies.map((c) =>
                c.replace(/;\s*domain=[^;]*/gi, "").replace(/;\s*secure/gi, ""),
              ),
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
          res.statusCode = err instanceof BodyTooLargeError ? 413 : 502;
          res.end(`kratos-dev-proxy: ${String(err)}`);
        });
      });
    },
  };
}

/**
 * Dev-only same-origin tunnel to bex-api (the API counterpart of
 * {@link kratosDevProxy}). A localhost page can't call `api.bex.co/graphql`
 * directly — prod CORS only allows `dashboard.bex.co`, and the `ory_kratos_session`
 * cookie is host-only on localhost (rewritten by the Kratos proxy on login), so a
 * cross-site call would be blocked and send no credential. Tunnelling `/graphql`
 * and `/v1/*` under the dev server's own origin makes the call same-site: the
 * browser attaches the localhost session cookie, which this forwards to bex-api
 * (auth.go reads `ory_kratos_session` and re-checks it against Kratos). The `/v1/*`
 * path also carries the live-log SSE stream, so response bodies must be streamed
 * instead of buffered. Opt in with:
 *
 *   VITE_API_URL=http://localhost:5173/graphql yarn dev
 *
 * Same middleware-before-nitro requirement as the Kratos proxy.
 */
function apiDevProxy(target = "https://api.bex.co/graphql"): Plugin {
  return {
    name: "bex:api-dev-proxy",
    apply: "serve",
    configureServer(server) {
      server.middlewares.use((req, res, next) => {
        if (req.url !== "/graphql" && !req.url?.startsWith("/v1/")) {
          return next();
        }
        void (async () => {
          const abort = new AbortController();
          res.once("close", () => abort.abort());
          const url =
            req.url === "/graphql"
              ? target
              : new URL(req.url ?? "/", new URL(target).origin).toString();
          const headers: Record<string, string> = {};
          for (const [k, v] of Object.entries(req.headers)) {
            if (typeof v !== "string") continue;
            if (
              [
                "host",
                "connection",
                "content-length",
                "accept-encoding",
              ].includes(k)
            )
              continue;
            headers[k] = v;
          }
          const upstream = await fetch(url, {
            method: req.method,
            headers,
            signal: abort.signal,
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
          if (res.headersSent) {
            res.destroy();
            return;
          }
          res.statusCode = err instanceof BodyTooLargeError ? 413 : 502;
          res.end(`api-dev-proxy: ${String(err)}`);
        });
      });
    },
  };
}

// Strip translator/dev `description:` fields from the locale catalogs in the
// PRODUCTION bundle (w9/m60 t002). Every `**/locales/<lang>.ts` entry is
// `{ message, description }`; `extractMessages()` (src/i18n/index.ts) keeps only
// `message` at runtime, but the ~4,900 description string literals still ship in
// the always-mounted entry chunk (~60–90 KB gzip of dead weight). This build-only
// transform removes them from the emitted code while leaving the source files
// (the authoring/translation docs) untouched; dev keeps descriptions. Every
// description is a double-quoted string preceded by the entry's `message`, so a
// comma-anchored strip is unambiguous; a malformed strip would fail the build
// loudly rather than corrupt a catalog silently.
function stripLocaleDescriptions(): Plugin {
  // Every catalog: `locales/<two-letter language>.ts` (src/i18n/config.ts).
  const LOCALE_FILE = /\/locales\/[a-z]{2}\.ts$/;
  const DESCRIPTION = /,\s*description:\s*"(?:[^"\\]|\\.)*"/g;
  return {
    name: "bex:strip-locale-descriptions",
    apply: "build",
    enforce: "pre",
    transform(code, id) {
      if (!LOCALE_FILE.test(id)) return null;
      return { code: code.replace(DESCRIPTION, ""), map: null };
    },
  };
}

// https://vite.dev/config/
export default defineConfig(({ mode }) => {
  // Vite loads .env after config evaluation unless the config explicitly asks
  // for it. The browser-facing URLs remain same-origin while their SSR siblings
  // double as the dev proxy's direct upstream targets.
  const env = loadEnv(mode, process.cwd(), "");
  const kratosPublicURL = env.VITE_KRATOS_PUBLIC_URL || "https://auth.bex.co";
  const kratosProxyTarget = env.VITE_KRATOS_SSR_URL || "https://auth.bex.co";
  const apiProxyTarget = env.VITE_SSR_API_URL || "https://api.bex.co/graphql";
  const securityHeaders = buildSecurityHeaders(
    kratosPublicURL,
    kratosProxyTarget,
    env.VITE_AGENT_ATTACHMENTS_ORIGIN || undefined,
    {
      apiURL: env.VITE_API_URL,
      agentStreamURL: env.VITE_AGENT_STREAM_URL,
      shellWsURL: env.VITE_SHELL_WS_URL || undefined,
      googleAnalytics: gaMeasurementId(env.VITE_GA_MEASUREMENT_ID) !== null,
    },
  );

  return {
    plugins: [
      stripLocaleDescriptions(),
      kratosDevProxy(kratosProxyTarget, kratosPublicURL),
      apiDevProxy(apiProxyTarget),
      devtools(),
      tsconfigPaths({ projects: ["./tsconfig.json"] }),
      tailwindcss(),
      tanstackStart({
        router: {
          codeSplittingOptions: {
            // `pendingComponent` is in no group, so it stays in the route's
            // reference file, which the route tree loads up front: a route's
            // skeleton paints while its own chunk is still downloading. Split
            // into that chunk, it would suspend with it and the router would
            // show its generic spinner instead (w3/066). Routes whose pending
            // frame is, or is drawn with, the page put the two back in one
            // chunk with a per-route `codeSplitGroupings`.
            // Must match vitest.config.ts's tanstackRouter() grouping.
            defaultBehavior: [
              ["component"],
              ["errorComponent"],
              ["notFoundComponent"],
            ],
          },
        },
      }),
      viteReact(),
      nitro({
        plugins: [
          "./server/plugins/mobile-association-content-type.ts",
          "./server/plugins/html-never-public.ts",
          "./server/plugins/security-headers-on-every-response.ts",
        ],
        // Global, not a `/assets/**` route: nitro-nightly 3.0.1-20260310
        // passes a routed middleware's `{ route, handler }` record to h3 as the
        // function, so every matching request answers 500. The handler returns
        // undefined for any path outside the asset directories
        // (`isAssetsPath`: `/_assets` and the retired `/assets`).
        handlers: [
          {
            route: "/**",
            middleware: true,
            handler: "./server/middleware/assets-miss.ts",
          },
        ],
        routeRules: buildRouteRules(securityHeaders),
      }),
      // `ANALYZE=1 yarn build` emits gitignored treemaps of the client and SSR
      // bundles; normal builds skip it (w9/m60 t005, w36/m1146 t006). Scoping
      // via `applyToEnvironment` keeps Nitro's final server build from
      // overwriting the client treemap at `.output/bundle-analysis.html`.
      ...(process.env.ANALYZE
        ? [
            ["client", ".output/bundle-analysis.html"],
            ["ssr", ".output/bundle-analysis-server.html"],
          ].map(([name, filename]): Plugin => ({
            ...(visualizer({
              filename,
              gzipSize: true,
              brotliSize: true,
            }) as Plugin),
            applyToEnvironment: (environment) => environment.name === name,
          }))
        : []),
    ],
    define: {
      // One id per build, so the dashboard's one reload on a failed chunk
      // load re-arms for each new build (src/common/lib/preload-error-reload.ts,
      // w4/651).
      "import.meta.env.VITE_BEX_BUILD_ID": JSON.stringify(
        Date.now().toString(36),
      ),
    },
    ssr: {
      // @ory/elements-react ships extensionless relative imports
      // (e.g. "./session-provider") that only resolve under bundler
      // resolution, not Node's strict ESM loader — bundle it for SSR too.
      noExternal: ["@ory/elements-react"],
    },
    build: {
      assetsDir: ASSETS_DIR,
      // No public sourcemaps (w9/m60 t005): the old `sourcemap: true` shipped
      // `.map` files into the public asset directory, exposing readable source and
      // adding weight. `"hidden"` would still emit those files; the dashboard
      // has no error-tracker map upload to justify keeping them, so `false`
      // ships none. Debug prod stack traces against the committed source / a
      // local sourcemapped build.
      sourcemap: false,
      manifest: true, // Generate .vite/manifest.json for deterministic asset resolution
      rollupOptions: {
        output: {
          manualChunks: vendorChunk,
        },
      },
    },
  };
});
