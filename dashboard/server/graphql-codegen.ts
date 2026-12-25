import { execFileSync } from "node:child_process";
import { resolve } from "node:path";
import type { Plugin } from "vite";

const DASHBOARD_DIR = resolve(import.meta.dirname, "..");

// A child process, because codegen.ts loads .env into process.env, which would
// outrank .env.local in the values Vite reads.
function generate(): void {
  execFileSync(process.execPath, ["scripts/generate-graphql.mjs"], {
    cwd: DASHBOARD_DIR,
    stdio: "inherit",
  });
}

/**
 * Generates src/graphql/, which is not committed, before anything reads it:
 * `vite dev`, `vite build` and every way of running Vitest, one test file from
 * an editor included. While a server watches, a saved, added or deleted
 * `.graphql` file generates it again; a document the schema refuses is reported
 * and leaves the last good code in place.
 */
export function graphqlCodegen(): Plugin {
  return {
    name: "bex:graphql-codegen",
    config: generate,
    configureServer(server) {
      let pending: NodeJS.Timeout | undefined;
      server.watcher.on("all", (_event, file) => {
        if (!file.endsWith(".graphql")) return;
        // One run for a burst of changes, such as a branch switch.
        clearTimeout(pending);
        pending = setTimeout(() => {
          try {
            generate();
          } catch {
            server.config.logger.error(
              "GraphQL codegen failed (above); src/graphql/ keeps its last good output.",
            );
          }
        }, 100);
      });
    },
  };
}
