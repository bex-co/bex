// @vitest-environment node
import { readdirSync, readFileSync, statSync } from "node:fs";
import { resolve } from "node:path";
import { generate } from "@graphql-codegen/cli";
import { describe, expect, it } from "vitest";
import config, {
  DEFAULT_SCHEMA_PATH,
  resolveCodegenSchema,
} from "../../../codegen";

const DASHBOARD_DIR = resolve(import.meta.dirname, "../../..");
const GOLDEN_SCHEMA_PATH = resolve(
  DASHBOARD_DIR,
  "../lego/backend/internal/api/testdata/schema.graphql",
);
const REPO_BLOB_LIMIT_BYTES = 1024 * 1024;
const GENERATED_FILE_BUDGET_BYTES = 300 * 1024;

describe("dashboard/codegen.ts", () => {
  it("defaults to the checked-in backend golden SDL offline", () => {
    expect(DEFAULT_SCHEMA_PATH).toBe(GOLDEN_SCHEMA_PATH);
    expect(statSync(DEFAULT_SCHEMA_PATH).isFile()).toBe(true);
    expect(resolveCodegenSchema({})).toBe(GOLDEN_SCHEMA_PATH);
    // VITE_API_URL in .env must not switch default codegen to HTTP.
    expect(
      resolveCodegenSchema({ VITE_API_URL: "http://localhost:8090/graphql" }),
    ).toBe(GOLDEN_SCHEMA_PATH);
    expect(
      resolveCodegenSchema({ SCHEMA_JSON: "   ", CODEGEN_SESSION_TOKEN: "" }),
    ).toBe(GOLDEN_SCHEMA_PATH);
  });

  it("honors SCHEMA_JSON over every other source", () => {
    expect(
      resolveCodegenSchema({
        SCHEMA_JSON: "/tmp/introspection.json",
        CODEGEN_SESSION_TOKEN: "ory_st_example",
        VITE_API_URL: "https://api.example.test/graphql",
      }),
    ).toBe("/tmp/introspection.json");
  });

  it("uses the authenticated live endpoint only when CODEGEN_SESSION_TOKEN is set", () => {
    expect(
      resolveCodegenSchema({ CODEGEN_SESSION_TOKEN: "ory_st_default" }),
    ).toEqual([
      {
        "http://localhost:8090/graphql": {
          headers: { "X-Session-Token": "ory_st_default" },
        },
      },
    ]);

    expect(
      resolveCodegenSchema({
        CODEGEN_SESSION_TOKEN: "ory_st_custom",
        VITE_API_URL: "https://api.example.test/graphql",
      }),
    ).toEqual([
      {
        "https://api.example.test/graphql": {
          headers: { "X-Session-Token": "ory_st_custom" },
        },
      },
    ]);
  });

  it("fails closed without allowPartialOutputs and keeps every generated file under 300 KB", () => {
    expect(config.allowPartialOutputs).toBeFalsy();

    const outputs = Object.keys(config.generates);
    expect(outputs).toContain("./src/graphql/schema-types.ts");
    expect(outputs).toContain("./src/graphql/");

    const graphqlDir = resolve(DASHBOARD_DIR, "src/graphql");
    const docsDir = resolve(graphqlDir, "documents");
    const docFiles = readdirSync(docsDir)
      .filter((name) => name.endsWith(".ts"))
      .sort();
    expect(docFiles.length).toBeGreaterThan(400);

    const checkedFiles = [
      resolve(graphqlDir, "schema-types.ts"),
      resolve(graphqlDir, "definitions.ts"),
      ...docFiles.map((name) => resolve(docsDir, name)),
    ];
    for (const fullPath of checkedFiles) {
      const size = statSync(fullPath).size;
      expect(size, fullPath).toBeLessThan(GENERATED_FILE_BUDGET_BYTES);
      expect(size, fullPath).toBeLessThan(REPO_BLOB_LIMIT_BYTES);
    }

    // Every generated document file is re-exported by definitions.ts (no stale orphans).
    const definitions = readFileSync(
      resolve(graphqlDir, "definitions.ts"),
      "utf8",
    );
    const exported = [
      ...definitions.matchAll(/from "\.\/documents\/([^"]+)";/g),
    ]
      .map((m) => `${m[1]}.ts`)
      .sort();
    expect(exported).toEqual(docFiles);
  });

  it("regenerates schema-types.ts and per-document modules cleanly offline", async () => {
    const schemaTypesTarget = config.generates["./src/graphql/schema-types.ts"];
    const splitTarget = config.generates["./src/graphql/"];
    expect(schemaTypesTarget).toBeDefined();
    expect(splitTarget).toBeDefined();

    const generated = await generate(
      {
        schema: DEFAULT_SCHEMA_PATH,
        silent: true,
        generates: {
          "./src/graphql/schema-types.ts": schemaTypesTarget!,
          "./src/graphql/": splitTarget!,
        },
      },
      false,
    );

    const byName = new Map<string, string>(
      generated.map((file: { filename: string; content: string }) => [
        file.filename,
        file.content,
      ]),
    );
    const schemaContent = byName.get("./src/graphql/schema-types.ts") ?? "";
    expect(schemaContent).toContain("export type Query =");
    expect(schemaContent).toContain("export type Mutation =");
    expect(Buffer.byteLength(schemaContent, "utf8")).toBeLessThan(
      GENERATED_FILE_BUDGET_BYTES,
    );

    const defsContent =
      byName.get("src/graphql/definitions.ts") ??
      byName.get("./src/graphql/definitions.ts") ??
      "";
    expect(defsContent).toContain('export * from "./schema-types";');
    expect(defsContent).toContain('from "./documents/WorkspacesDocument";');
    expect(generated.length).toBeGreaterThan(400);
  }, 30_000);
});
