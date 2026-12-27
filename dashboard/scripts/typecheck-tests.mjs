// The second check of `yarn typecheck`, after `tsc -b`: the whole tree with its
// tests (tsconfig.test.json). Run from the package root.
//
// It keeps build info, so a repeat takes seconds. TypeScript then starts with
// changed files, in an order that depends on what earlier runs saved, and the
// router's types can come out wrong in that order: a test that reads
// `router.state` of a router of its own, checked first, turns the app's matches
// into `RouteMatch<unknown, …>`, which is 12 errors in four files nobody
// touched. TypeScript saves them, so every later run repeats them. So a check
// that failed with build info runs once more without it, and that answer
// counts. A check that passes, or had none to reuse (CI), runs once. `tsc -b`
// needs no such step: its build info holds no errors to repeat.
import { spawnSync } from "node:child_process";
import { existsSync, readFileSync, rmSync } from "node:fs";

const PROJECT = "tsconfig.test.json";
const [, buildInfo] =
  /"tsBuildInfoFile":\s*"([^"]+)"/.exec(readFileSync(PROJECT, "utf8")) ?? [];
if (!buildInfo) throw new Error(`${PROJECT} names no tsBuildInfoFile`);

/** Runs tsc and returns its exit code, or ends this script if tsc was killed. */
function check() {
  const { status, signal, error } = spawnSync(
    process.execPath,
    ["node_modules/typescript/bin/tsc", "-p", PROJECT],
    { stdio: "inherit" },
  );
  if (error) throw error;
  if (signal) {
    console.error(`typecheck: tsc -p ${PROJECT} was ended by ${signal}`);
    process.exit(1);
  }
  return status;
}

const reused = existsSync(buildInfo);
let status = check();
if (status !== 0 && reused) {
  console.error(
    `typecheck: tsc -p ${PROJECT} failed with an earlier run's build info (${buildInfo}); checking again without it`,
  );
  rmSync(buildInfo, { force: true });
  status = check();
  if (status === 0) {
    console.error(
      "typecheck: it passes without it, so the errors above came from the old build info and do not count",
    );
  }
}
process.exit(status);
