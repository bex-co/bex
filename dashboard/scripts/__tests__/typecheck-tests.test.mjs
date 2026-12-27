// @vitest-environment node
import { spawnSync } from "node:child_process";
import {
  copyFileSync,
  existsSync,
  mkdirSync,
  mkdtempSync,
  readFileSync,
  rmSync,
  symlinkSync,
  writeFileSync,
} from "node:fs";
import { tmpdir } from "node:os";
import { dirname, join, resolve } from "node:path";
import { afterEach, beforeEach, describe, expect, it } from "vitest";

const dashboard = resolve(import.meta.dirname, "../..");
const BUILD_INFO = "node_modules/.tmp/tsconfig.test.tsbuildinfo";
const RETRY = "checking again without it";
const DO_NOT_COUNT = "do not count";

let root;
const path = (file) => join(root, file);
const write = (file, text) => {
  mkdirSync(dirname(path(file)), { recursive: true });
  writeFileSync(path(file), text);
};

function run(file, ...args) {
  const { status, stdout, stderr } = spawnSync(
    process.execPath,
    [file, ...args],
    { cwd: root, encoding: "utf8" },
  );
  return { status, output: stdout + stderr };
}
const typecheck = () => run(join(dashboard, "scripts/typecheck-tests.mjs"));

// A small package with the dashboard's own tsconfigs and TypeScript.
beforeEach(() => {
  root = mkdtempSync(join(tmpdir(), "typecheck-tests-"));
  for (const file of ["tsconfig.app.json", "tsconfig.test.json"]) {
    copyFileSync(join(dashboard, file), path(file));
  }
  write("src/a.ts", "export const a: number = 1;\n");
  write("src/a.test.ts", 'import { a } from "./a";\nexport const b = a;\n');
  mkdirSync(path("node_modules"));
  symlinkSync(
    join(dashboard, "node_modules/typescript"),
    path("node_modules/typescript"),
  );
});
afterEach(() => rmSync(root, { recursive: true, force: true }));

describe("the type check that includes the tests", () => {
  it("passes over an error only its build info has, and says so", () => {
    expect(typecheck()).toEqual({ status: 0, output: "" });
    // An error the sources do not have, saved as an earlier run saved it.
    const info = JSON.parse(readFileSync(path(BUILD_INFO), "utf8"));
    const file = info.fileNames.findIndex((name) => name.endsWith("/a.ts"));
    const error = { start: 0, length: 6, code: 2345, category: 1 };
    info.semanticDiagnosticsPerFile = [
      [file + 1, [{ ...error, messageText: "made up" }]],
    ];
    writeFileSync(path(BUILD_INFO), JSON.stringify(info));
    const alone = run(
      "node_modules/typescript/bin/tsc",
      "-p",
      "tsconfig.test.json",
    );
    expect(alone.status).not.toBe(0);
    expect(alone.output).toContain("made up");

    const checked = typecheck();
    expect(checked.output).toContain(RETRY);
    expect(checked.output).toContain(DO_NOT_COUNT);
    expect(checked.status).toBe(0);
    // The error is gone from the build info too.
    expect(typecheck()).toEqual({ status: 0, output: "" });
  });

  it.each(["src/a.ts", "src/a.test.ts"])(
    "fails on a type error in %s, with build info or without",
    (file) => {
      expect(typecheck().status).toBe(0);
      write(file, 'export const a: number = "one";\n');
      const again = typecheck();
      expect(again.status).not.toBe(0);
      expect(again.output).toContain("TS2322");
      expect(again.output).toContain(RETRY);
      expect(again.output).not.toContain(DO_NOT_COUNT);

      rmSync(path(BUILD_INFO));
      const first = typecheck();
      expect(first.status).not.toBe(0);
      expect(first.output).toContain("TS2322");
      expect(first.output).not.toContain(RETRY);
    },
  );

  it("starts no second check when the first is stopped", () => {
    expect(typecheck().status).toBe(0);
    rmSync(path("node_modules/typescript"));
    write(
      "node_modules/typescript/bin/tsc",
      `require("node:fs").appendFileSync("runs", "x");
process.kill(process.pid, "SIGTERM");
setInterval(() => {}, 1000);
`,
    );
    const stopped = typecheck();
    expect(stopped.status).not.toBe(0);
    expect(stopped.output).toContain("SIGTERM");
    expect(readFileSync(path("runs"), "utf8")).toBe("x");
    expect(existsSync(path(BUILD_INFO))).toBe(true);
  });
});
