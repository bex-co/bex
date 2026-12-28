// What scripts/node-test-setup.js promises the app's *.test.ts files.
const assert = require("node:assert/strict");
const { spawnSync } = require("node:child_process");
const fs = require("node:fs");
const os = require("node:os");
const path = require("node:path");
const { test } = require("node:test");
require("./node-test-setup");

test("toEqual counts a key that holds undefined, and the class of an object", () => {
  expect({ a: 1, b: [2] }).toEqual({ a: 1, b: [2] });
  assert.throws(() => expect({ a: undefined }).toEqual({}), /toEqual/);
  expect({ a: undefined }).not.toEqual({});
  class Point {
    x = 1;
  }
  assert.throws(() => expect(new Point()).toEqual({ x: 1 }), /toEqual/);
});

test("a test that never ends fails by name at the limit, also with a live interval", () => {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), "node-test-setup-"));
  try {
    fs.writeFileSync(
      path.join(dir, "pending.test.js"),
      'it("waits for nothing", () => new Promise(() => {}));\n',
    );
    fs.writeFileSync(
      path.join(dir, "interval.test.js"),
      'it("holds an interval", () => {\n' +
        "  setInterval(() => {}, 10);\n" +
        "  return new Promise(() => {});\n" +
        "});\n" +
        'it("runs after it", () => {});\n',
    );
    const started = Date.now();
    const run = spawnSync(
      process.execPath,
      [
        "--test",
        "--test-force-exit",
        "--test-reporter=tap",
        "--require",
        require.resolve("./node-test-setup"),
        path.join(dir, "pending.test.js"),
        path.join(dir, "interval.test.js"),
      ],
      {
        encoding: "utf8",
        env: { ...process.env, MOBILE_TEST_LIMIT_MS: "500" },
        timeout: 15_000,
      },
    );
    assert.equal(run.signal, null, "the run did not end by itself");
    assert.equal(run.status, 1, run.stdout);
    assert.match(run.stdout, /^not ok \d+ - waits for nothing$/m);
    assert.match(run.stdout, /^not ok \d+ - holds an interval$/m);
    assert.match(run.stdout, /^ok \d+ - runs after it$/m);
    assert.ok(Date.now() - started < 10_000);
  } finally {
    fs.rmSync(dir, { recursive: true, force: true });
  }
});
