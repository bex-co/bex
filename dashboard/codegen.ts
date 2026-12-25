import type { CodegenConfig } from "@graphql-codegen/cli";
import type { Types } from "@graphql-codegen/plugin-helpers";
import * as addPlugin from "@graphql-codegen/add";
import { config as dotenvConfig } from "dotenv";
import {
  buildASTSchema,
  concatAST,
  validate,
  type DocumentNode,
  type GraphQLSchema,
} from "graphql";
import { dirname, posix, resolve } from "node:path";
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

/**
 * What the schema refuses in the documents, read as one because they share
 * fragments. Each problem names the operation or fragment, the file and the
 * line. Codegen's own check runs after a preset, too late for this one.
 */
export function documentProblems(
  schema: GraphQLSchema,
  documents: DocumentNode[],
): string[] {
  const merged = concatAST(documents);
  return validate(schema, merged).map((error) => {
    const at = error.nodes?.[0]?.loc;
    const inside = merged.definitions.find(
      ({ loc }) =>
        at &&
        loc?.source === at.source &&
        loc.start <= at.start &&
        at.end <= loc.end,
    );
    const name = inside && "name" in inside ? inside.name?.value : undefined;
    return `${name ?? "(unnamed)"}: ${error}`;
  });
}

function pluginText(output: Types.PluginOutput): {
  prepend: string;
  content: string;
} {
  if (typeof output === "string") {
    return { prepend: "", content: output };
  }
  return {
    prepend: (output.prepend ?? []).join("\n"),
    content: output.content,
  };
}

/**
 * Splits GraphQL operation & fragment `TypedDocumentNode` ASTs into one tiny ES
 * module per document under `src/graphql/documents/<DocName>.ts`, with
 * `src/graphql/definitions.ts` as a pure named re-export index (w36/m1146 t005).
 *
 * Why per-document modules instead of one monolithic `definitions.ts` (or even
 * per-`.graphql`-file outputs): Rollup assigns every ES module to a single
 * chunk, so any module sharing even one loader/provider query pins every other
 * operation in that module into the client entry chunk. Per-document modules
 * let Rollup assign each operation AST to its own lazy route chunk (cutting
 * entry-chunk `OperationDefinition`s from 454 to < 60) while keeping every file
 * tiny (well below the 1 MiB artifact guard) and preserving the stable
 * `@/graphql/definitions` import path across the codebase.
 */
const splitDocumentsPreset: Types.OutputPreset = {
  async buildGeneratesSection(options) {
    const schema = options.schemaAst ?? buildASTSchema(options.schema);
    const opsPlugin = options.pluginMap["typescript-operations"];
    const docPlugin = options.pluginMap["typed-document-node"];
    if (!opsPlugin || !docPlugin) {
      throw new Error(
        "splitDocumentsPreset requires typescript-operations and typed-document-node plugins",
      );
    }

    // `schemaAst` can come from another copy of graphql (the CLI's ES module
    // beside this file's CommonJS), whose schemas this copy's validate refuses.
    const problems = documentProblems(
      buildASTSchema(options.schema),
      options.documents.flatMap(({ document }) => document ?? []),
    );
    if (problems.length > 0) throw new Error(problems.join("\n\n"));

    const baseDir = options.baseOutputDir.replace(/\/+$/, "");
    const pluginInfo = { outputFile: posix.join(baseDir, "definitions.ts") };
    const opsOut = pluginText(
      await opsPlugin.plugin(
        schema,
        options.documents,
        options.config,
        pluginInfo,
      ),
    );
    const docOut = pluginText(
      await docPlugin.plugin(
        schema,
        options.documents,
        options.config,
        pluginInfo,
      ),
    );

    // Extract helper type declarations emitted by typescript-operations
    // (`Exact`, `InputMaybe`, `Incremental`, etc.) while dropping its relative
    // `./schema-types` import line (each document file imports `../schema-types`
    // only when its own types reference `Types.`).
    const helperLines: string[] = [];
    const exactLines: string[] = [];
    for (const line of opsOut.prepend.split("\n")) {
      const trimmed = line.trim();
      if (!trimmed || trimmed.startsWith("import ")) continue;
      if (trimmed.startsWith("export type Incremental")) {
        helperLines.push(line);
      } else if (!trimmed.startsWith("/**")) {
        exactLines.push(line);
      }
    }
    const exactHelper = exactLines.join("\n").trim();

    // Parse every top-level `export type <Name> = ...;` block emitted by
    // typescript-operations.
    const typeDecls = new Map<string, string>();
    for (const rawBlock of opsOut.content.split(/(?=^export type )/m)) {
      const block = rawBlock.trim();
      if (!block) continue;
      const nameMatch = /^export type (\w+)\b/.exec(block);
      if (!nameMatch) {
        throw new Error(
          `splitDocumentsPreset: unexpected typescript-operations block: ${block.slice(0, 120)}`,
        );
      }
      typeDecls.set(nameMatch[1]!, block);
    }

    // Parse every `export const <DocName> = ... as unknown as DocumentNode<Res, Vars>;`
    // emitted by typed-document-node. Fail closed if any non-empty line is missed.
    const docRegex =
      /^export const (\w+) = .+ as unknown as DocumentNode<(\w+),\s*(\w+)>;$/;
    const docs: Array<{
      name: string;
      resType: string;
      varsType: string;
      statement: string;
    }> = [];
    for (const rawLine of docOut.content.split("\n")) {
      const line = rawLine.trim();
      if (!line) continue;
      const match = docRegex.exec(line);
      if (!match) {
        throw new Error(
          `splitDocumentsPreset: unexpected typed-document-node line: ${line.slice(0, 120)}`,
        );
      }
      docs.push({
        name: match[1]!,
        resType: match[2]!,
        varsType: match[3]!,
        statement: line,
      });
    }
    docs.sort((a, b) => a.name.localeCompare(b.name));

    const claimedTypes = new Set<string>();
    const sections: Types.GenerateOptions[] = [];
    const barrelLines: string[] = [
      'export * from "./schema-types";',
      ...helperLines,
    ];

    const addSection = (filename: string, content: string) => {
      sections.push({
        filename,
        pluginMap: { add: addPlugin },
        plugins: [{ add: { content } }],
        config: {},
        schema: options.schema,
        schemaAst: schema,
        documents: [],
      });
    };

    for (const doc of docs) {
      const localTypes: string[] = [];
      const exportedTypeNames: string[] = [];
      if (doc.varsType !== "unknown") {
        const decl = typeDecls.get(doc.varsType);
        if (!decl) {
          throw new Error(
            `splitDocumentsPreset: missing variables type ${doc.varsType} for ${doc.name}`,
          );
        }
        claimedTypes.add(doc.varsType);
        localTypes.push(decl);
        exportedTypeNames.push(doc.varsType);
      }
      const resDecl = typeDecls.get(doc.resType);
      if (!resDecl) {
        throw new Error(
          `splitDocumentsPreset: missing result type ${doc.resType} for ${doc.name}`,
        );
      }
      claimedTypes.add(doc.resType);
      localTypes.push(resDecl);
      exportedTypeNames.push(doc.resType);

      const typesBody = localTypes.join("\n\n");
      const fileLines: string[] = [];
      if (/\bTypes\./.test(typesBody)) {
        fileLines.push('import type * as Types from "../schema-types";');
      }
      fileLines.push(
        'import type { TypedDocumentNode as DocumentNode } from "@graphql-typed-document-node/core";',
      );
      if (exactHelper && /\bExact</.test(typesBody)) {
        fileLines.push(exactHelper);
      }
      fileLines.push("", typesBody, "", doc.statement);

      addSection(
        posix.join(baseDir, "documents", `${doc.name}.ts`),
        fileLines.join("\n"),
      );

      const reExports = [
        doc.name,
        ...exportedTypeNames.map((t) => `type ${t}`),
      ].join(", ");
      barrelLines.push(
        `export { ${reExports} } from "./documents/${doc.name}";`,
      );
    }

    const unclaimed = [...typeDecls.keys()].filter(
      (name) => !claimedTypes.has(name),
    );
    if (unclaimed.length > 0) {
      throw new Error(
        `splitDocumentsPreset: unclaimed operation types: ${unclaimed.join(", ")}`,
      );
    }

    addSection(posix.join(baseDir, "definitions.ts"), barrelLines.join("\n"));

    return sections;
  },
};

const config: CodegenConfig = {
  overwrite: true,
  schema: resolveCodegenSchema(),
  generates: {
    // Keep the complete schema surface available to the few dashboard helpers
    // that intentionally consume schema types rather than operation results.
    "./src/graphql/schema-types.ts": {
      plugins: ["typescript"],
      config: typeConfig,
    },
    "./src/graphql/": {
      documents: ["src/**/*.graphql"],
      preset: splitDocumentsPreset,
      plugins: ["typescript-operations", "typed-document-node"],
      config: operationsConfig,
    },
  },
};

export default config;
