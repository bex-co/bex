// Removes stale generated files in src/graphql/documents/ that are no longer
// referenced by src/graphql/definitions.ts after an operation or fragment is
// deleted from a .graphql file (w36/m1146 t005).
import { readdirSync, readFileSync, rmSync } from "node:fs";
import { join } from "node:path";
import { fileURLToPath } from "node:url";

const GRAPHQL_DIR = fileURLToPath(new URL("../src/graphql/", import.meta.url));
const DEFINITIONS_PATH = join(GRAPHQL_DIR, "definitions.ts");
const DOCUMENTS_DIR = join(GRAPHQL_DIR, "documents");

const definitions = readFileSync(DEFINITIONS_PATH, "utf8");
const referenced = new Set(
  [...definitions.matchAll(/from\s+"\.\/documents\/([^"]+)";/g)].map(
    (m) => `${m[1]}.ts`,
  ),
);

if (referenced.size === 0) {
  throw new Error(
    "prune-graphql-documents: definitions.ts references zero ./documents/* files; refusing to prune",
  );
}

for (const name of readdirSync(DOCUMENTS_DIR)) {
  if (name.endsWith(".ts") && !referenced.has(name)) {
    rmSync(join(DOCUMENTS_DIR, name));
  }
}
