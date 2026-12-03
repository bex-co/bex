import { describe, expect, it } from "vitest";
import { codedGraphQLError } from "@/test/mocks/apollo";
import {
  MAX_REPO_ENVIRONMENTS,
  MAX_REPO_ENVIRONMENT_BYTES,
  REPO_STEP_LIMITS,
  STEP_NAME_PATTERN,
  repoEnvironmentBytes,
  repoEnvironmentErrorKey,
  repoEnvironmentProblem,
  repoStepProblems,
  trimRepoSteps,
} from "@/features/agent-environment/lib/repo-environments";
import { goIntConstant, goRegexp } from "@/test/go-source";

const P = "agentEnvironment.repoEnvs.";

describe("repoStepProblems (ADR109 D3)", () => {
  it.each([
    ["deps", null],
    ["Build 2", null],
    ["lint.ci", null],
    ["type_check-all", null],
    ["9lives", null],
    ["a".repeat(64), null],
    ["a".repeat(65), `${P}nameInvalid`],
    ["-deps", `${P}nameInvalid`],
    [".hidden", `${P}nameInvalid`],
    ["deps/ci", `${P}nameInvalid`],
    ["déps", `${P}nameInvalid`],
  ])("judges the name %j", (name, problem) => {
    expect(repoStepProblems("setup", [{ name, run: "true" }])[0].name).toBe(
      problem,
    );
  });

  it("judges trimmed values, as the card sends them", () => {
    expect(
      repoStepProblems("setup", [{ name: "  deps ", run: " npm ci\n" }]),
    ).toEqual([{ name: null, run: null }]);
  });

  it("flags a repeated name on its later rows only", () => {
    expect(
      repoStepProblems("checks", [
        { name: "test", run: "npm test" },
        { name: "lint", run: "npm run lint" },
        { name: "test", run: "npm t" },
      ]).map((p) => p.name),
    ).toEqual([null, null, `${P}nameDuplicate`]);
  });

  // The two lists are separate: setup "test" and check "test" may coexist.
  it("scopes uniqueness to one list", () => {
    expect(repoStepProblems("setup", [{ name: "test", run: "x" }])).toEqual([
      { name: null, run: null },
    ]);
  });

  it("requires both halves of a row that has either", () => {
    expect(
      repoStepProblems("setup", [
        { name: "deps", run: "  " },
        { name: "", run: "npm ci" },
      ]),
    ).toEqual([
      { name: null, run: `${P}runRequired` },
      { name: `${P}nameRequired`, run: null },
    ]);
  });

  it("ignores a blank row, including for duplicates", () => {
    expect(
      repoStepProblems("setup", [
        { name: " ", run: "" },
        { name: "", run: "" },
      ]),
    ).toEqual([
      { name: null, run: null },
      { name: null, run: null },
    ]);
  });

  // Each list's own byte cap, counted in UTF-8 bytes as the server's len().
  it.each([
    ["setup", 8 * 1024, `${P}setupRunTooLong`],
    ["checks", 2 * 1024, `${P}checkRunTooLong`],
  ] as const)("caps a %s command at %i bytes", (kind, max, problem) => {
    const run = (text: string) =>
      repoStepProblems(kind, [{ name: "a", run: text }])[0].run;
    expect(run("x".repeat(max))).toBeNull();
    expect(run("x".repeat(max + 1))).toBe(problem);
    // "é" is two bytes: half as many fit.
    expect(run("é".repeat(max / 2))).toBeNull();
    expect(run("é".repeat(max / 2 + 1))).toBe(problem);
    expect(run("echo a\0b")).toBe(problem);
  });
});

describe("repoEnvironmentProblem", () => {
  const step = (name: string) => ({ name, run: "true" });
  const many = (n: number) =>
    Array.from({ length: n }, (_, i) => step(`s${i}`));

  it("needs at least one step or check", () => {
    expect(repoEnvironmentProblem([], [])).toBe(`${P}environmentEmpty`);
    expect(repoEnvironmentProblem([step("deps")], [])).toBeNull();
    expect(repoEnvironmentProblem([], [step("test")])).toBeNull();
  });

  it("caps each list at 10", () => {
    expect(repoEnvironmentProblem(many(10), many(10))).toBeNull();
    expect(repoEnvironmentProblem(many(11), [])).toBe(`${P}setupTooMany`);
    expect(repoEnvironmentProblem([], many(11))).toBe(`${P}checksTooMany`);
  });

  // bex-api also caps the encoded total (maxRepoEnvironmentBytes): per-row
  // valid rows the card would send but the server refuses (w4/xxx).
  it("flags a per-row-valid environment past the 64 KiB encoded total", () => {
    const big = (name: string) => ({ name, run: "x".repeat(8 * 1024) });
    const nine = Array.from({ length: 9 }, (_, i) => big(`s${i}`));
    // Every row is within its own caps; only the total is over.
    expect(
      repoStepProblems("setup", nine).every(
        (p) => p.name == null && p.run == null,
      ),
    ).toBe(true);
    expect(repoEnvironmentProblem(nine, [])).toBe(`${P}environmentTooLarge`);
  });

  it("counts both lists toward the total", () => {
    const setup = Array.from({ length: 10 }, (_, i) => ({
      name: `s${i}`,
      run: "x".repeat(5 * 1024),
    }));
    const checks = Array.from({ length: 10 }, (_, i) => ({
      name: `c${i}`,
      run: "y".repeat(2 * 1024),
    }));
    expect(repoEnvironmentProblem(setup, checks)).toBe(
      `${P}environmentTooLarge`,
    );
  });

  it("allows an environment just under the total", () => {
    const setup = Array.from({ length: 7 }, (_, i) => ({
      name: `s${i}`,
      run: "x".repeat(8 * 1024),
    }));
    expect(repoEnvironmentBytes(setup, [])).toBeLessThan(
      MAX_REPO_ENVIRONMENT_BYTES,
    );
    expect(repoEnvironmentProblem(setup, [])).toBeNull();
  });
});

describe("trimRepoSteps", () => {
  it("keeps the order, trims, and drops blank rows", () => {
    expect(
      trimRepoSteps([
        { name: " build ", run: " npm run build\n" },
        { name: "", run: "   " },
        { name: "deps", run: "npm ci" },
      ]),
    ).toEqual([
      { name: "build", run: "npm run build" },
      { name: "deps", run: "npm ci" },
    ]);
  });
});

describe("repoEnvironmentBytes", () => {
  // Hand-computed from Go's encoding/json: the JSON text's UTF-8 length,
  // plus five bytes for each `<`, `>` and `&` Go escapes as \u00XX.
  it.each([
    ["empty lists", [], [], 2 + 2],
    ["one step", [{ name: "a", run: "b" }], [], 24 + 2],
    [
      "html characters",
      [{ name: "a", run: "a<b&c>d" }],
      [],
      30 + 3 * 5 + 2,
    ],
    ["multibyte run", [{ name: "a", run: "é" }], [], 23 + 2 + 2],
    [
      "quotes, backslash and newline",
      [{ name: "a", run: 'a"b\\c\nd' }],
      [],
      23 + 10 + 2,
    ],
    [
      "control character",
      [{ name: "a", run: "x\x01y" }],
      [{ name: "c", run: "z" }],
      31 + 24,
    ],
  ])("counts %s as bex-api does", (_label, setup, checks, bytes) => {
    expect(repoEnvironmentBytes(setup, checks)).toBe(bytes);
  });

  it("upper-bounds a lone surrogate the transport replaces", () => {
    // JSON carries the lone surrogate as the 6-byte escape \ud800 …
    const bytes = repoEnvironmentBytes([{ name: "a", run: "x\ud800y" }], []);
    expect(bytes).toBe(23 + 8 + 2);
    // … while bex-api decodes it to U+FFFD (3 bytes) before counting, for
    // 30 here. The estimate stays above the server's, so the card never
    // calls valid what the server refuses.
    expect(bytes).toBeGreaterThanOrEqual(30);
  });

  // Seeded sweep of per-row-valid environments across the cap: the loop
  // bound is computed outside the loop, and the counter proves both the
  // under and the over region were actually hit.
  it("flags exactly the environments past the cap", () => {
    let state = 0x12345678;
    const random = () => {
      state = (Math.imul(state ^ (state >>> 15), state | 1) + 0x6d2b79f5) | 0;
      return ((state ^ (state >>> 14)) >>> 0) / 4294967296;
    };
    const seen = new Set<string>();
    const target = 60;
    for (let i = 0; i < target; i++) {
      const count = 1 + Math.floor(random() * 10);
      const runLength = Math.floor(random() * (8 * 1024 + 1));
      const setup = Array.from({ length: count }, (_, n) => ({
        name: `s${n}`,
        run: "x".repeat(runLength),
      }));
      const region =
        repoEnvironmentBytes(setup, []) < MAX_REPO_ENVIRONMENT_BYTES
          ? "under"
          : "over";
      seen.add(region);
      expect(
        repoStepProblems("setup", setup).every(
          (p) => p.name == null && p.run == null,
        ),
      ).toBe(true);
      expect(repoEnvironmentProblem(setup, [])).toBe(
        region === "over" ? `${P}environmentTooLarge` : null,
      );
    }
    expect(seen.has("under")).toBe(true);
    expect(seen.has("over")).toBe(true);
  });

  it("allows exactly at the cap and refuses one byte past it", () => {
    const base = Array.from({ length: 10 }, (_, i) => ({
      name: `s${i}`,
      run: "x".repeat(6500),
    }));
    const pad = MAX_REPO_ENVIRONMENT_BYTES - repoEnvironmentBytes(base, []);
    expect(pad).toBeGreaterThan(0);
    const last = base[base.length - 1]!;
    const at = [
      ...base.slice(0, -1),
      { ...last, run: `${last.run}${"x".repeat(pad)}` },
    ];
    expect(repoEnvironmentBytes(at, [])).toBe(MAX_REPO_ENVIRONMENT_BYTES);
    expect(
      repoStepProblems("setup", at).every(
        (p) => p.name == null && p.run == null,
      ),
    ).toBe(true);
    expect(repoEnvironmentProblem(at, [])).toBeNull();
    const past = [
      ...base.slice(0, -1),
      { ...last, run: `${last.run}${"x".repeat(pad + 1)}` },
    ];
    expect(repoEnvironmentProblem(past, [])).toBe(`${P}environmentTooLarge`);
  });
});

describe("repoEnvironmentErrorKey", () => {
  it.each([
    [{ field: "repo" }, `${P}repoInvalid`],
    [{ field: "setup", index: 2 }, `${P}setupRefused`],
    [{ field: "checks", name: "test" }, `${P}checksRefused`],
    [{ field: "environment" }, `${P}environmentTooLarge`],
    [{ field: "other" }, `${P}invalid`],
    [{}, `${P}invalid`],
  ])("words AGENT_REPO_ENVIRONMENT_INVALID on %j", (params, key) => {
    expect(
      repoEnvironmentErrorKey(
        codedGraphQLError("AGENT_REPO_ENVIRONMENT_INVALID", params),
      ),
    ).toBe(key);
  });

  it.each([
    ["AGENT_REPO_ENVIRONMENT_LIMIT_EXCEEDED", `${P}limitExceeded`],
    ["AGENT_REPO_ENVIRONMENT_NOT_FOUND", `${P}notFound`],
    ["AGENT_REPO_ENVIRONMENTS_UNAVAILABLE", `${P}unavailable`],
    ["FORBIDDEN", `${P}forbidden`],
    ["INTERNAL", `${P}saveFailed`],
  ])("words %s", (code, key) => {
    expect(repoEnvironmentErrorKey(codedGraphQLError(code))).toBe(key);
  });

  it("falls back for a transport failure", () => {
    expect(repoEnvironmentErrorKey(new Error("Failed to fetch"))).toBe(
      `${P}saveFailed`,
    );
  });
});

// The client mirror of ADR109 D3's limits reads the server's own constants, so
// the two cannot drift apart.
describe("repository environment limits match bex-api", () => {
  const source = "lego/backend/internal/agentsessions/repo_environment.go";
  it("has the same counts, byte limits and name rule", () => {
    expect(MAX_REPO_ENVIRONMENTS).toBe(
      goIntConstant(source, "maxRepoEnvironments"),
    );
    expect(REPO_STEP_LIMITS.setup).toEqual({
      maxSteps: goIntConstant(source, "maxRepoSetupSteps"),
      maxRunBytes: goIntConstant(source, "maxRepoSetupRunBytes"),
    });
    expect(REPO_STEP_LIMITS.checks).toEqual({
      maxSteps: goIntConstant(source, "maxRepoChecks"),
      maxRunBytes: goIntConstant(source, "maxRepoCheckRunBytes"),
    });
    expect(goRegexp(source, "repoStepNamePattern")).toBe(
      STEP_NAME_PATTERN.source,
    );
  });

  it("has the same encoded-total cap", () => {
    expect(MAX_REPO_ENVIRONMENT_BYTES).toBe(
      goIntConstant(source, "maxRepoEnvironmentBytes"),
    );
  });
});
