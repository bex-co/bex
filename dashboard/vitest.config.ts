import { defineConfig } from "vitest/config";
import react from "@vitejs/plugin-react-swc";
import os from "os";
import path from "path";
import { tanstackRouter } from "@tanstack/router-plugin/vite";
import { graphqlCodegen } from "./server/graphql-codegen.ts";
import { oryToasts } from "./server/ory-toasts.ts";

// Cap local worker concurrency so parallel agent sessions on one host do not
// oversubscribe CPU and trigger unrelated RTL timeouts (CI runs alone on a
// dedicated runner; override explicitly with BEX_VITEST_MAX_WORKERS). At most
// eight, and four on a machine that is already busy: on 20 cores at a load of
// about 60, the same 511 tests took 143 s with eight, one of them past
// testTimeout, and 92 s with four; at a load of 33, 35 s and 41 s.
const maxWorkers = (() => {
  const raw = process.env.BEX_VITEST_MAX_WORKERS?.trim();
  if (raw) {
    const parsed = Number.parseInt(raw, 10);
    if (Number.isFinite(parsed) && parsed > 0) return parsed;
  }
  if (process.env.CI) return undefined;
  const cores = os.cpus().length;
  const idle = cores - os.loadavg()[0];
  return Math.max(4, Math.floor(Math.min(8, cores / 2, idle)));
})();

// Ship gate 3 lists the tests a push can reach with `vitest list --filesOnly`,
// given the files it changed in BEX_VITEST_RELATED, one per line, and then runs
// that list under this config as it is. vitest 5's `related` follows the setup
// files too, and setup.ts imports every locale and about 120 other files, so a
// change to any of them would select every test: the list leaves them out
// (w22/163). scripts/dashboard_test_selection.py stands in for what they reach.
const related = process.env.BEX_VITEST_RELATED?.split("\n").filter(Boolean);

export default defineConfig({
  plugins: [
    graphqlCodegen(),
    tanstackRouter({
      target: "react",
      autoCodeSplitting: true,
      quoteStyle: "double",
      semicolons: true,
      routeFileIgnorePattern: "__tests__",
      codeSplittingOptions: {
        // `pendingComponent` stays in the route's reference file so its
        // skeleton paints while the route's chunk loads (w3/066). Must match
        // vite.config.ts's tanstackStart() grouping.
        defaultBehavior: [
          ["component"],
          ["errorComponent"],
          ["notFoundComponent"],
        ],
      },
    }),
    react(),
    // As vite.config.ts does, so a test meets Ory's toasts where a person does.
    oryToasts(),
  ],
  test: {
    globals: true,
    environment: "jsdom",
    // One zone for every test, whatever the machine's: CI runs in UTC, and a
    // test that only passes in the author's zone (w21/m337) fails there. The
    // hydration probe switches zones itself (src/test/hydration.ts).
    env: { TZ: "UTC" },
    ...(maxWorkers !== undefined ? { maxWorkers } : {}),
    // Ends a test that hangs, and judges no test's speed: with several ship
    // gates on one machine a test that takes a second alone passed 10 s
    // (w9-routine/172).
    testTimeout: 30000,
    // The sweep hydration-probes every page-level test's first render
    // (src/test/route-hydration-sweep.ts, w21/m337).
    setupFiles: related
      ? []
      : ["./src/test/setup.ts", "./src/test/route-hydration-sweep.ts"],
    ...(related ? { related } : {}),
    // Ory Elements' entries ship extensionless relative imports that only a
    // bundler resolves, as vite.config.ts's `ssr.noExternal` says; inlined, a
    // test can render its real flow components (w7/085).
    server: { deps: { inline: ["@ory/elements-react"] } },
    coverage: {
      provider: "v8",
      reporter: ["text-summary"],
      exclude: [
        "node_modules/",
        "src/test/",
        "**/*.d.ts",
        "**/*.config.*",
        "**/mockData",
        "dist/",
      ],
    },
  },
  resolve: {
    alias: {
      "@": path.resolve(import.meta.dirname, "./src"),
    },
  },
});
