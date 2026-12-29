// What scripts/node-test-setup.js and scripts/harness.js promise the tests:
// each test has a time limit, and a rendered one ends clean and starts clean,
// whether the test before it passed or failed. A case that needs a run of its
// own runs its files through Node's runner, as `yarn test:unit` does.
const assert = require("node:assert/strict");
const { spawnSync } = require("node:child_process");
const fs = require("node:fs");
const os = require("node:os");
const path = require("node:path");
const { timer } = require("rxjs");
const { enableMockTimers, test } = require("./harness");

/** The environment of a run of its own, not one reporting to this runner. */
function ownRun() {
  const env = { ...process.env };
  delete env.NODE_TEST_CONTEXT;
  return env;
}

/** The flags of `yarn test:unit`, with a report that is easy to read here. */
const FLAGS = require("../package.json")
  .scripts["test:unit"].split(" $(")[0]
  .replace("=spec", "=tap")
  .split(" ")
  .slice(1);

/**
 * Runs `files` (name -> source) with Node's runner, as `yarn test:unit` does.
 * A file requires the harness as HARNESS, and a package with `need`.
 */
function run(files, env = {}) {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), "harness-"));
  try {
    for (const [name, source] of Object.entries(files))
      fs.writeFileSync(
        path.join(dir, name),
        `const HARNESS = ${JSON.stringify(require.resolve("./harness"))};\n` +
          `const need = (name) => require(require.resolve(name, { paths: [${JSON.stringify(__dirname)}] }));\n` +
          source,
      );
    const started = Date.now();
    const result = spawnSync(
      process.execPath,
      [...FLAGS, ...Object.keys(files).map((name) => path.join(dir, name))],
      {
        cwd: path.dirname(__dirname),
        encoding: "utf8",
        env: { ...ownRun(), ...env },
        timeout: 30_000,
        // A runner that is stopped, or never leaves a loop, ends by no other.
        killSignal: "SIGKILL",
      },
    );
    assert.equal(result.signal, null, "the run did not end by itself");
    return { ...result, ms: Date.now() - started };
  } finally {
    fs.rmSync(dir, { recursive: true, force: true });
  }
}

test("toEqual counts a key that holds undefined, and the class of an object", () => {
  expect({ a: 1, b: [2] }).toEqual({ a: 1, b: [2] });
  assert.throws(() => expect({ a: undefined }).toEqual({}), /toEqual/);
  expect({ a: undefined }).not.toEqual({});
  class Point {
    x = 1;
  }
  assert.throws(() => expect(new Point()).toEqual({ x: 1 }), /toEqual/);
});

test("what a test leaves behind is gone for the next one, whether it passed or failed", () => {
  const { status, stdout } = run({
    "leftovers-tests.js": `
const assert = require("node:assert/strict");
const React = need("react");
const { createRoot, loadApp, onReset, resetToLoaded, test } = require(HARNESS);
const adapters = { "a-native-module": { value: 1 } };
loadApp(adapters);
const kept = ["loaded"];
const byKey = new Map([["key", "loaded"]]);
resetToLoaded(kept, byKey);
let resets = 0;
onReset(() => void (resets += 1));
let mounted = 0;
let ticks = 0;
function Ticking() {
  React.useEffect(() => {
    mounted += 1;
    return () => void (mounted -= 1);
  }, []);
  return null;
}
for (const [index, outcome] of ["passes", "fails"].entries()) {
  test(\`a test that \${outcome} leaves a root, timers and changes behind\`, async () => {
    const root = createRoot();
    await React.act(async () => root.render(React.createElement(Ticking)));
    setInterval(() => void (ticks += 1), 1);
    setTimeout(() => void (ticks += 1), 1);
    adapters["a-native-module"].value = 2;
    adapters["another-module"] = {};
    kept.push(outcome);
    byKey.set("key", outcome);
    assert.equal(mounted, 1);
    if (outcome === "fails") throw new Error("failed on purpose");
  });
  test(\`the test after one that \${outcome} starts clean\`, async () => {
    assert.equal(mounted, 0, "the root is still mounted");
    const before = ticks;
    await new Promise((resolve) => setTimeout(resolve, 20));
    assert.equal(ticks, before, "a timer still runs");
    assert.deepEqual(adapters, { "a-native-module": { value: 1 } });
    assert.deepEqual(kept, ["loaded"]);
    assert.deepEqual([...byKey], [["key", "loaded"]]);
    assert.equal(resets, 2 * index + 2);
  });
}
`,
  });
  assert.equal(status, 1, stdout);
  assert.match(
    stdout,
    /^not ok \d+ - a test that fails leaves a root, timers and changes behind$/m,
  );
  for (const name of [
    "a test that passes leaves a root, timers and changes behind",
    "the test after one that passes starts clean",
    "the test after one that fails starts clean",
  ])
    assert.match(stdout, new RegExp(`^ok \\d+ - ${name}$`, "m"));
});

test("a test that never ends fails by name at the limit, also with a live interval", () => {
  const { status, stdout, ms } = run(
    {
      "pending.test.js": `it("waits for nothing", () => new Promise(() => {}));`,
      "interval.test.js": `
it("holds an interval", () => {
  setInterval(() => {}, 10);
  return new Promise(() => {});
});
it("runs after it", () => {});
`,
      "pending-tests.js": `
const { test } = require(HARNESS);
test("a rendered test waits for nothing", () => new Promise(() => {}));
`,
      "interval-tests.js": `
const { test } = require(HARNESS);
test("a rendered test holds an interval", () => {
  setInterval(() => {}, 10);
  return new Promise(() => {});
});
test("a rendered test runs after it", () => {});
`,
    },
    { MOBILE_TEST_LIMIT_MS: "500" },
  );
  assert.equal(status, 1, stdout);
  for (const name of ["waits for nothing", "holds an interval"]) {
    assert.match(stdout, new RegExp(`^not ok \\d+ - ${name}$`, "m"));
    assert.match(
      stdout,
      new RegExp(`^not ok \\d+ - a rendered test ${name}$`, "m"),
    );
  }
  assert.match(stdout, /^ok \d+ - runs after it$/m);
  assert.match(stdout, /^ok \d+ - a rendered test runs after it$/m);
  assert.ok(ms < 20_000, `took ${ms} ms`);
  // At the line of its file that declared it (two lines of `run`'s first).
  assert.match(stdout, /^ {2}location: '.*\/pending\.test\.js:3:1'$/m);
  assert.match(stdout, /^ {2}location: '.*\/pending-tests\.js:5:1'$/m);
});

// What the pipe to the runner cannot hold yet stays in the file's process, up to
// a limit. On Node 22, 120 reports are between the two on macOS, 200 on Linux.
for (const count of [120, 200])
  test(`the last of ${count} tests is reported also when the runner was too busy to read`, () => {
    const { status, stdout, stderr } = run({
      "held.test.js": `
const { spawn } = require("node:child_process");
// The runner stands still until a second after the last test.
process.kill(process.ppid, "SIGSTOP");
for (let i = 1; i <= ${count}; i++)
  it("case " + i, () => {
    if (i < ${count}) return;
    const goOn = "sleep 1; kill -CONT " + process.ppid;
    spawn("sh", ["-c", goOn], { detached: true, stdio: "ignore" }).unref();
    throw new Error("failed on purpose");
  });
`,
    });
    const reported = stdout.match(/^(not )?ok \d+ - case \d+$/gm);
    assert.equal(reported?.length, count);
    assert.equal(reported.at(-1), `not ok ${count} - case ${count}`);
    assert.equal(status, 1, stdout);
    assert.doesNotMatch(stderr, /held\.test\.js/);
  });

test("a file that ends before its report does fails the run by name", () => {
  const { status, stdout, stderr } = run({
    "leaves.test.js": `
it("is reported", () => {});
it("ends the process", () => process.exit(0));
it("never runs", () => {});
`,
    "whole.test.js": `it("is reported too", () => {});`,
  });
  assert.equal(status, 1, stdout);
  assert.match(stderr, /leaves\.test\.js/);
  assert.doesNotMatch(stderr, /whole\.test\.js/);
});

// An rxjs action ends from inside its own timer, as the app's time limit does
// once it fires: a later tick must not run it again, on every Node 22
// (`enableMockTimers`).
test("an rxjs action that ran stays done on the mock clock", (t) => {
  enableMockTimers(t, { apis: ["setInterval"] });
  let fired = 0;
  timer(1_000).subscribe(() => fired++);
  t.mock.timers.tick(1_000);
  t.mock.timers.tick(1_000);
  assert.equal(fired, 1);
});
