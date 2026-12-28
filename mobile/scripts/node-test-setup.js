// The globals of the app's *.test.ts files, on Node's own test runner:
// `node --test --test-force-exit --require ./scripts/node-test-setup.js <files>`.
const nodeTest = require("node:test");
const { isDeepStrictEqual } = require("node:util");
const { expect } = require("expect");
const { loadAppWith } = require("./load-app");

/**
 * How long one test may run. A test that never ends fails by name at this
 * limit, and --test-force-exit then ends a process that a timer of its keeps
 * alive. The runner's own --test-timeout cannot be used: on Node 22 it limits
 * each file as well.
 */
const TEST_LIMIT_MS = Number(process.env.MOBILE_TEST_LIMIT_MS || 20_000);
exports.TEST_LIMIT_MS = TEST_LIMIT_MS;

/** `run` with the limit, unless the test names its own. */
const limited = (run) => {
  const as = (mode) => (name, options, fn) =>
    typeof options === "function"
      ? run(name, { timeout: TEST_LIMIT_MS, ...mode }, options)
      : run(name, { timeout: TEST_LIMIT_MS, ...mode, ...options }, fn);
  return Object.assign(as({}), {
    only: as({ only: true }),
    skip: as({ skip: true }),
    todo: as({ todo: true }),
  });
};

expect.extend({
  // As the app's tests have always read it: a key that holds `undefined` is
  // still a key, and an instance of a class is no plain object.
  toEqual(received, expected) {
    const pass = isDeepStrictEqual(received, expected);
    const hint = this.utils.matcherHint("toEqual", undefined, undefined, {
      isNot: this.isNot,
    });
    return {
      pass,
      message: () =>
        pass
          ? `${hint}\n\nExpected: not ${this.utils.printExpected(expected)}`
          : `${hint}\n\n${this.utils.printDiffOrStringify(expected, received, "Expected", "Received", true)}`,
    };
  },
});

loadAppWith({});
Object.assign(globalThis, {
  describe: nodeTest.describe,
  it: limited(nodeTest.it),
  test: limited(nodeTest.test),
  beforeAll: nodeTest.before,
  afterAll: nodeTest.after,
  beforeEach: nodeTest.beforeEach,
  afterEach: nodeTest.afterEach,
  expect,
});
