// @vitest-environment node
import { statSync } from "node:fs";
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

  it("fails closed without allowPartialOutputs and keeps every generated file under 1 MiB", () => {
    expect(config.allowPartialOutputs).toBeFalsy();

    const outputs = Object.keys(config.generates);
    expect(outputs).toContain("./src/graphql/schema-types.ts");
    expect(outputs).toContain("./src/graphql/definitions.ts");

    for (const relPath of outputs) {
      const fullPath = resolve(DASHBOARD_DIR, relPath);
      expect(statSync(fullPath).size).toBeLessThan(REPO_BLOB_LIMIT_BYTES);
    }
  });

  it("regenerates schema-types.ts cleanly offline via @graphql-codegen/typescript", async () => {
    const schemaTypesTarget = config.generates["./src/graphql/schema-types.ts"];
    expect(schemaTypesTarget).toBeDefined();

    const generated = await generate(
      {
        schema: DEFAULT_SCHEMA_PATH,
        silent: true,
        generates: {
          "./src/graphql/schema-types.ts": schemaTypesTarget!,
        },
      },
      false,
    );

    expect(generated).toHaveLength(1);
    const content = generated[0]!.content;
    expect(content).toContain("export type Query =");
    expect(content).toContain("export type Mutation =");
    expect(Buffer.byteLength(content, "utf8")).toBeLessThan(
      REPO_BLOB_LIMIT_BYTES,
    );
  }, 30_000);
});
