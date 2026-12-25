// @vitest-environment node
import { spawnSync } from "node:child_process";
import {
  mkdirSync,
  mkdtempSync,
  readdirSync,
  readFileSync,
  rmSync,
  statSync,
  symlinkSync,
  writeFileSync,
} from "node:fs";
import { tmpdir } from "node:os";
import { join, resolve } from "node:path";
import { afterEach, beforeEach, describe, expect, it } from "vitest";
import { DEFAULT_SCHEMA_PATH, resolveCodegenSchema } from "../../../codegen";

const DASHBOARD_DIR = resolve(import.meta.dirname, "../../..");
const GOLDEN_SCHEMA_PATH = resolve(
  DASHBOARD_DIR,
  "../lego/backend/internal/api/testdata/schema.graphql",
);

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

  // A rebase over a commit that still changed one can bring it back.
  it("keeps the generated files out of git", () => {
    const { stdout } = spawnSync("git", ["ls-files", "src/graphql"], {
      cwd: DASHBOARD_DIR,
      encoding: "utf8",
    });
    const committed = stdout.trim().split("\n");
    expect(committed).toContain("src/graphql/__tests__/codegen.test.ts");
    expect(
      committed.filter((file) => !file.startsWith("src/graphql/__tests__/")),
    ).toEqual([]);
  });

  // One module per document, so a route's chunk holds only its own (w36/m1146).
  it("splits the documents into modules the index re-exports", () => {
    const graphqlDir = resolve(DASHBOARD_DIR, "src/graphql");
    const modules = readdirSync(resolve(graphqlDir, "documents")).sort();
    expect(modules.length).toBeGreaterThan(400);
    const index = readFileSync(resolve(graphqlDir, "definitions.ts"), "utf8");
    const exported = [...index.matchAll(/from "\.\/documents\/([^"]+)";/g)]
      .map((m) => `${m[1]}.ts`)
      .sort();
    expect(exported).toEqual(modules);
  });
});

// The script every command runs, on a tree of its own.
describe("yarn codegen", () => {
  let dir: string;

  beforeEach(() => {
    dir = mkdtempSync(join(tmpdir(), "bex-codegen-"));
    symlinkSync(
      resolve(DASHBOARD_DIR, "node_modules"),
      join(dir, "node_modules"),
    );
    write("schema.graphql", "type Query { a: String b: String }");
    write("src/feature/api/first.graphql", "query First { a }");
    write("src/feature/api/second.graphql", "query Second { b }");
  });
  afterEach(() => rmSync(dir, { recursive: true, force: true }));

  function write(path: string, text: string) {
    mkdirSync(resolve(dir, path, ".."), { recursive: true });
    writeFileSync(join(dir, path), text);
  }

  function codegen() {
    const { status, stderr } = spawnSync(
      process.execPath,
      [resolve(DASHBOARD_DIR, "scripts/generate-graphql.mjs")],
      {
        cwd: dir,
        encoding: "utf8",
        env: { ...process.env, SCHEMA_JSON: "schema.graphql" },
      },
    );
    return { status, stderr };
  }

  /** Every generated file's text, by its path under src/graphql/. */
  function generated(): Record<string, string> {
    const root = join(dir, "src/graphql");
    return Object.fromEntries(
      readdirSync(root, { recursive: true })
        .map(String)
        .filter((file) => statSync(join(root, file)).isFile())
        .sort()
        .map((file) => [file, readFileSync(join(root, file), "utf8")]),
    );
  }

  it("fails without the schema, and writes nothing", () => {
    rmSync(join(dir, "schema.graphql"));
    const { status, stderr } = codegen();
    expect(status).toBe(1);
    expect(stderr).toContain("the GraphQL schema is missing: schema.graphql");
    expect(readdirSync(join(dir, "src"))).toEqual(["feature"]);
  });

  it("names the operation a schema change broke, and keeps the last good code", () => {
    expect(codegen().status).toBe(0);
    const before = generated();
    write("schema.graphql", "type Query { a: String }");
    const { status, stderr } = codegen();
    expect(status).toBe(1);
    expect(stderr).toContain('Second: Cannot query field "b" on type "Query"');
    expect(stderr).toContain("src/feature/api/second.graphql:1:16");
    expect(generated()).toEqual(before);
  });

  it("fails when it finds no documents", () => {
    rmSync(join(dir, "src/feature"), { recursive: true });
    expect(codegen().status).toBe(1);
  });

  it("removes a deleted operation's module and leaves the others untouched", () => {
    expect(codegen().status).toBe(0);
    expect(Object.keys(generated())).toEqual([
      "definitions.ts",
      "documents/FirstDocument.ts",
      "documents/SecondDocument.ts",
      "schema-types.ts",
    ]);
    const first = join(dir, "src/graphql/documents/FirstDocument.ts");
    const { ino, mtimeMs } = statSync(first);
    rmSync(join(dir, "src/feature/api/second.graphql"));
    expect(codegen().status).toBe(0);
    const after = generated();
    expect(Object.keys(after)).toEqual([
      "definitions.ts",
      "documents/FirstDocument.ts",
      "schema-types.ts",
    ]);
    expect(after["definitions.ts"]).not.toContain("Second");
    expect(statSync(first)).toMatchObject({ ino, mtimeMs });
  });
});
