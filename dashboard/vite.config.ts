import { defineConfig, loadEnv, type ESTree, type Plugin } from "vite";

import { devtools } from "@tanstack/devtools-vite";
import tsconfigPaths from "vite-tsconfig-paths";

import { tanstackStart } from "@tanstack/react-start/plugin/vite";

import viteReact from "@vitejs/plugin-react";
import tailwindcss from "@tailwindcss/vite";
import { nitro } from "nitro/vite";
import { visualizer } from "rollup-plugin-visualizer";
import { ASSETS_DIR } from "./server/assets-paths";
import { apiDevProxy, kratosDevProxy } from "./server/dev-proxy";
import {
  buildRouteRules,
  buildSecurityHeaders,
} from "./server/security-headers";
import { graphqlCodegen } from "./server/graphql-codegen";
import { watchLimit } from "./server/watch-limit";
import { gaMeasurementId } from "./src/common/lib/google-analytics";
import { SUPPORTED_LANGUAGES } from "./src/i18n/config";
import {
  flattenEnglishCatalog,
  localeChunkHrefs,
} from "./server/locale-catalogs";
import { oryLocales } from "./server/ory-locales";
import { oryToasts } from "./server/ory-toasts";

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
    // Only the Radix modules the entry reaches: every page loads this whole
    // chunk before hydration. The others (the slider, cmdk's and Ory's own
    // copies) stay in the chunks of the lazy routes that use them.
    name: "vendor-radix",
    test: (id: string) =>
      /[/\\]node_modules[/\\]@radix-ui[/\\]/.test(id) && entryGraph.has(id),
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

// https://vite.dev/config/
export default defineConfig(({ mode }) => {
  // Vite loads .env after config evaluation unless the config explicitly asks
  // for it. The browser-facing URLs remain same-origin while their SSR siblings
  // double as the dev proxy's direct upstream targets.
  const env = loadEnv(mode, process.cwd(), "");
  const kratosPublicURL =
    env.VITE_KRATOS_PUBLIC_URL || "https://dashboard.bex.co/kratos";
  const kratosProxyTarget =
    env.VITE_KRATOS_SSR_URL || "https://dashboard.bex.co/kratos";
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
      watchLimit(),
      // First: the app imports src/graphql/, which only exists once generated.
      graphqlCodegen(),
      // Reads the client entry's static graph for the `index` chunk group.
      clientEntryGraph(),
      // The production bundle ships every `**/locales/en.ts` catalog as bare
      // message strings, as the other languages' are written, without the
      // translator `description`s and `{ message }` wrappers dev and tests
      // read (w9/m60 t002, w36/m1147), and the server build learns each
      // catalog's client chunk to modulepreload it (server/locale-catalogs.ts).
      flattenEnglishCatalog(),
      localeChunkHrefs(SUPPORTED_LANGUAGES),
      // Ory Elements' own text ships in the dashboard's languages, not the
      // package's 83 (w22/139, server/ory-locales.ts).
      oryLocales(SUPPORTED_LANGUAGES),
      // Ory Elements' messages are toasts of the app's own Toaster.
      oryToasts(),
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
        // `scripts/auth-oauth21-e2e.sh` builds for its own stack, and leaves
        // the checkout's `.output/` as it is.
        output: { dir: process.env.DASHBOARD_OUTPUT_DIR },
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
      // One id per build, which counts its own reloads for a chunk that would
      // not load (src/common/lib/preload-error-reload.ts, w4/651).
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
