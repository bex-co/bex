import { defineConfig, loadEnv, type ESTree, type Plugin } from "vite";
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
import { SUPPORTED_LANGUAGES } from "./src/i18n/config";
import {
  flattenLocaleCatalogs,
  localeChunkHrefs,
} from "./server/locale-catalogs";

// Peel stable, rarely-changing vendor libraries into their own chunks so a
// tenant/app source change doesn't invalidate the (large) React/Radix/Apollo
// download in every returning user's cache (w9/m60 t005). React and its
// runtime deps must stay in ONE chunk to avoid a split-init cycle. Rolldown
// gives a group its captured modules' dependencies too, so React's group
// captures first: Apollo's and Radix's would otherwise take React with them.
const VENDOR_CHUNKS = [
  {
    name: "vendor-react",
    test: /[/\\]node_modules[/\\](react|react-dom|scheduler|use-sync-external-store)[/\\]/,
    priority: 4,
  },
  {
    name: "vendor-radix",
    test: /[/\\]node_modules[/\\]@radix-ui[/\\]/,
    priority: 3,
  },
  {
    name: "vendor-apollo",
    test: /[/\\]node_modules[/\\]@apollo[/\\]/,
    priority: 2,
  },
];

// The modules the client entry imports statically, every one of which loads
// before hydration. Once any chunk group is set, Rolldown 1.5 no longer folds
// the ones a lazy route also imports into the entry: it splits them into a
// chunk per set of importers, ~380 files where Rollup emitted one. Grouping
// them keeps them in the entry chunk, as Rollup did. A module that only
// re-exports (`@/graphql/definitions`, lucide-react's index) passes on just
// the names its importer takes, so the documents and icons that only lazy
// routes use stay in their chunks.
const entryGraph = new Set<string>();

/** The names a module takes from another; "all" for a namespace or none. */
type Wanted = Set<string> | "all";

interface Binding {
  source: string;
  name: string;
}

/** A statement TypeScript erases: a type, or a type-only import or export. */
function isTypeOnly(
  node: ESTree.Statement | ESTree.Directive | ESTree.ModuleDeclaration,
): boolean {
  if (node.type === "ImportDeclaration") return node.importKind === "type";
  if (
    node.type === "ExportNamedDeclaration" ||
    node.type === "ExportAllDeclaration"
  ) {
    if (node.exportKind === "type") return true;
    if (node.type === "ExportNamedDeclaration" && node.declaration) {
      return (
        node.declaration.type.startsWith("TS") ||
        ("declare" in node.declaration && node.declaration.declare === true)
      );
    }
    return false;
  }
  return (
    node.type.startsWith("TS") &&
    node.type !== "TSEnumDeclaration" &&
    node.type !== "TSModuleDeclaration" &&
    node.type !== "TSImportEqualsDeclaration" &&
    node.type !== "TSExportAssignment"
  );
}

const nameOf = (name: ESTree.ModuleExportName) =>
  name.type === "Literal" ? name.value : name.name;

function importedName(spec: ESTree.ImportDeclarationSpecifier): string {
  if (spec.type === "ImportSpecifier") return nameOf(spec.imported);
  return spec.type === "ImportDefaultSpecifier" ? "default" : "*";
}

/**
 * What a module that only re-exports passes on: each exported name's source
 * and its name there, and its `export * from` sources. Null when the module
 * has code of its own.
 */
function reexportsOf(
  program: ESTree.Program,
): { named: Map<string, Binding>; stars: string[] } | null {
  const named = new Map<string, Binding>();
  const stars: string[] = [];
  const imported = new Map<string, Binding>();
  const local: Array<[string, string]> = [];
  for (const node of program.body) {
    if (node.type === "ExpressionStatement" && node.directive) continue;
    if (isTypeOnly(node)) continue;
    if (node.type === "ExportAllDeclaration" && !node.exported) {
      stars.push(node.source.value);
    } else if (node.type === "ImportDeclaration") {
      for (const spec of node.specifiers) {
        imported.set(spec.local.name, {
          source: node.source.value,
          name: importedName(spec),
        });
      }
    } else if (node.type === "ExportNamedDeclaration" && !node.declaration) {
      for (const spec of node.specifiers) {
        if (spec.exportKind === "type") continue;
        const [exported, name] = [nameOf(spec.exported), nameOf(spec.local)];
        if (node.source)
          named.set(exported, { source: node.source.value, name });
        else local.push([exported, name]);
      }
    } else {
      return null;
    }
  }
  for (const [exported, name] of local) {
    const binding = imported.get(name);
    if (!binding) return null;
    named.set(exported, binding);
  }
  return { named, stars };
}

/** The names a module takes from each source it imports or re-exports. */
function importsOf(program: ESTree.Program): Map<string, Wanted> {
  const wanted = new Map<string, Wanted>();
  const add = (source: string, names: Wanted) => {
    const had = wanted.get(source);
    wanted.set(
      source,
      had === "all" || names === "all"
        ? "all"
        : new Set([...(had ?? []), ...names]),
    );
  };
  for (const node of program.body) {
    if (isTypeOnly(node)) continue;
    if (node.type === "ImportDeclaration") {
      const names = node.specifiers
        .filter(
          (spec) =>
            spec.type !== "ImportSpecifier" || spec.importKind !== "type",
        )
        .map(importedName);
      if (names.length === 0 && node.specifiers.length > 0) continue;
      add(
        node.source.value,
        names.length === 0 || names.includes("*") ? "all" : new Set(names),
      );
    } else if (
      (node.type === "ExportNamedDeclaration" ||
        node.type === "ExportAllDeclaration") &&
      node.source
    ) {
      add(node.source.value, "all");
    }
  }
  return wanted;
}

function clientEntryGraph(): Plugin {
  return {
    name: "bex:client-entry-graph",
    async buildEnd() {
      entryGraph.clear();
      if (this.environment.name !== "client") return;
      const programs = new Map<string, ESTree.Program | null>();
      const programOf = (id: string) => {
        if (!programs.has(id)) {
          const code = this.getModuleInfo(id)?.code;
          let program: ESTree.Program | null = null;
          const lang = /\.[cm]?(tsx?|jsx)$/.exec(id)?.[1] as
            "ts" | "tsx" | "jsx" | undefined;
          for (const as of [lang ?? "js", "js"] as const) {
            if (program || !code) break;
            try {
              program = this.parse(code, { lang: as });
            } catch {
              // Not this language, or not JavaScript at all (a stylesheet):
              // its resolved imports are followed instead.
            }
          }
          programs.set(id, program);
        }
        return programs.get(id) ?? null;
      };
      const resolveFrom = async (importer: string, source: string) =>
        (await this.resolve(source, importer))?.id;
      // The names already followed through each module; "*" for all of it.
      const followed = new Map<string, Set<string>>();
      const pending: Array<[string, Wanted]> = [...this.getModuleIds()]
        .filter((id) => this.getModuleInfo(id)?.isEntry)
        .map((id) => [id, "all"]);
      for (let next = pending.pop(); next; next = pending.pop()) {
        const [id, wanted] = next;
        const info = this.getModuleInfo(id);
        const seen = followed.get(id) ?? new Set<string>();
        followed.set(id, seen);
        if (!info || seen.has("*")) continue;
        entryGraph.add(id);
        const program = programOf(id);
        const barrel = wanted !== "all" && program && reexportsOf(program);
        if (barrel) {
          for (const name of wanted) {
            if (seen.has(name)) continue;
            seen.add(name);
            const binding = barrel.named.get(name);
            const targets = binding
              ? [binding]
              : barrel.stars.map((source) => ({ source, name }));
            for (const target of targets) {
              const targetId = await resolveFrom(id, target.source);
              if (targetId) {
                pending.push([
                  targetId,
                  target.name === "*" ? "all" : new Set([target.name]),
                ]);
              }
            }
          }
          continue;
        }
        seen.add("*");
        if (!program) {
          for (const target of info.importedIds) pending.push([target, "all"]);
          continue;
        }
        for (const [source, names] of importsOf(program)) {
          const targetId = await resolveFrom(id, source);
          if (targetId) pending.push([targetId, names]);
        }
      }
    },
  };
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
      // Reads the client entry's static graph for the `index` chunk group.
      clientEntryGraph(),
      // The production bundle ships every `**/locales/<lang>.ts` catalog as
      // bare message strings, without the translator `description`s and
      // `{ message }` wrappers dev and tests read (w9/m60 t002, w36/m1147),
      // and the server build learns each catalog's client chunk
      // to modulepreload it (server/locale-catalogs.ts).
      flattenLocaleCatalogs(),
      localeChunkHrefs(SUPPORTED_LANGUAGES),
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
        // function, so every matching request answers 500. Each handler passes
        // on the paths it does not own; `own-response` comes first because it
        // wraps the answers of all that follow.
        handlers: [
          "./server/middleware/own-response.ts",
          "./server/middleware/assets-miss.ts",
          "./server/middleware/association-miss.ts",
        ].map((handler) => ({ route: "/**", middleware: true, handler })),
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
      rolldownOptions: {
        output: {
          codeSplitting: {
            groups: [
              ...VENDOR_CHUNKS,
              {
                name: "index",
                test: (id: string) => entryGraph.has(id),
                priority: 1,
              },
            ],
          },
        },
      },
    },
  };
});
