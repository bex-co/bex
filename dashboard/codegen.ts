import type { CodegenConfig } from "@graphql-codegen/cli";
import { config as dotenvConfig } from "dotenv";
import { dirname, resolve } from "node:path";
import { fileURLToPath } from "node:url";

const CODEGEN_DIR = dirname(fileURLToPath(import.meta.url));
const DEFAULT_API_URL = "http://localhost:8090/graphql";

// Default offline schema: the backend's golden SDL, kept in lockstep with
// bex-api's served schema by TestGraphQLSchemaMatchesTheGolden
// (lego/backend/internal/api/schema_golden_test.go).
export const DEFAULT_SCHEMA_PATH = resolve(
  CODEGEN_DIR,
  "../lego/backend/internal/api/testdata/schema.graphql",
);

// Load environment variables from .env file (e.g. VITE_API_URL for live-server
// overrides when CODEGEN_SESSION_TOKEN is also supplied).
dotenvConfig({ path: resolve(CODEGEN_DIR, ".env"), quiet: true });

// Schema resolution order:
// 1. SCHEMA_JSON — explicit introspection JSON or SDL file path (dump JSON via
//    `SCHEMA_DUMP_PATH=... go test ./internal/api -run TestDumpGraphQLSchema`).
// 2. CODEGEN_SESSION_TOKEN — live bex-api GraphQL endpoint (VITE_API_URL or
//    http://localhost:8090/graphql, docs/ADR006-bex-api.md) authenticated with
//    an Ory session token via X-Session-Token (docs/ADR012-auth.md).
// 3. DEFAULT_SCHEMA_PATH — checked-in backend golden SDL (works offline with
//    zero env vars; VITE_API_URL alone in .env does not switch to HTTP).
export function resolveCodegenSchema(
  env: NodeJS.ProcessEnv = process.env,
): NonNullable<CodegenConfig["schema"]> {
  const schemaJSON = env.SCHEMA_JSON?.trim();
  if (schemaJSON) {
    return schemaJSON;
  }

  const sessionToken = env.CODEGEN_SESSION_TOKEN?.trim();
  if (sessionToken) {
    const apiUrl = env.VITE_API_URL?.trim() || DEFAULT_API_URL;
    return [{ [apiUrl]: { headers: { "X-Session-Token": sessionToken } } }];
  }

  return DEFAULT_SCHEMA_PATH;
}

const typeConfig = {
  avoidOptionals: {
    // Use `null` for nullable fields instead of optionals
    field: true,
    // Allow nullable input fields to remain unspecified
    inputValue: false,
  },
  // Use `unknown` instead of `any` for unconfigured scalars
  defaultScalarType: "unknown",
  // Map DateTimeISO to string type
  scalars: {
    DateTimeISO: "string",
    JSONObject: "Record<string, unknown>",
  },
  // Apollo Client always includes `__typename` fields
  nonOptionalTypename: true,
  // Apollo Client doesn't add `__typename` to root operation types.
  skipTypeNameForRoot: true,
  useTypeImports: true,
} as const;

const operationsConfig = {
  ...typeConfig,
  importSchemaTypesFrom: "./src/graphql/schema-types.ts",
  namespacedImportName: "Types",
};

const ORGANIZATIONS_DOCUMENTS = "src/features/organizations/**/*.graphql";
const SANDBOX_GROUPS_DOCUMENTS = "src/features/sandbox-groups/**/*.graphql";
const AGENT_SESSIONS_DOCUMENTS = "src/features/agent-sessions/**/*.graphql";

const config: CodegenConfig = {
  overwrite: true,
  schema: resolveCodegenSchema(),
  // Each operations output names its own documents (below): a top-level list
  // would add every document to every output.
  // Don't exit with non-zero status when there are no documents
  ignoreNoDocuments: true,
  generates: {
    // Keep the complete schema surface available to the few dashboard helpers
    // that intentionally consume schema types rather than operation results.
    "./src/graphql/schema-types.ts": {
      plugins: ["typescript"],
      config: typeConfig,
    },
    // GraphQL Codegen v6's operations plugin owns its utility/input types. Keep
    // it separate from the full schema output, then re-export the schema types
    // so existing dashboard imports continue to have one stable entry point.
    // A feature's documents can be generated into a file of their own, which
    // definitions.ts re-exports, so that no generated file reaches the 1 MiB
    // blob limit (scripts/repo-artifact-guard.sh, w1/m657): the organizations
    // documents (and their OrganizationFields fragment) are the first, the
    // sandbox groups' (w1/m658) the second, the agent sessions' (w2/091) the
    // third. Split only documents whose fragments no other feature spreads.
    "./src/graphql/definitions.ts": {
      documents: [
        "src/**/*.graphql",
        `!${ORGANIZATIONS_DOCUMENTS}`,
        `!${SANDBOX_GROUPS_DOCUMENTS}`,
        `!${AGENT_SESSIONS_DOCUMENTS}`,
      ],
      plugins: [
        {
          add: {
            content: [
              'export * from "./schema-types";',
              'export * from "./definitions-organizations";',
              'export * from "./definitions-sandbox-groups";',
              'export * from "./definitions-agent-sessions";',
            ].join("\n"),
          },
        },
        "typescript-operations",
        "typed-document-node",
      ],
      config: operationsConfig,
    },
    "./src/graphql/definitions-organizations.ts": {
      documents: [ORGANIZATIONS_DOCUMENTS],
      plugins: ["typescript-operations", "typed-document-node"],
      config: operationsConfig,
    },
    "./src/graphql/definitions-sandbox-groups.ts": {
      documents: [SANDBOX_GROUPS_DOCUMENTS],
      plugins: ["typescript-operations", "typed-document-node"],
      config: operationsConfig,
    },
    "./src/graphql/definitions-agent-sessions.ts": {
      documents: [AGENT_SESSIONS_DOCUMENTS],
      plugins: ["typescript-operations", "typed-document-node"],
      config: operationsConfig,
    },
  },
};

export default config;
