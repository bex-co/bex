// The globals of the app's *.test.ts files, on Node's own test runner:
// `node --test --test-force-exit --require ./scripts/node-test-setup.js <files>`.
const nodeTest = require("node:test");
const { isDeepStrictEqual } = require("node:util");
const vm = require("node:vm");
const { expect } = require("expect");
const { loadAppWith } = require("./load-app");

// A file's process reports its tests through this pipe, and --test-force-exit
// ends the process without waiting for what the pipe did not take yet: with a
// runner too busy to read, the last tests are lost and the run still passes, or
// Node 22's runner waits forever for half a message (nodejs/node#64833). A
// blocking pipe takes all of it. In the runner itself stdout is not that pipe.
if (process.env.NODE_TEST_CONTEXT) process.stdout._handle?.setBlocking?.(true);

/**
 * How long one test may run. A test that never ends fails by name at this
 * limit, and --test-force-exit then ends a process that a timer of its keeps
 * alive. The runner's own --test-timeout cannot be used: on Node 22 it limits
 * each file as well. A rendered test of 5 s took 21 s in a ship gate that ran
 * the backend's tests beside it, so the limit leaves room for a busy machine.
 */
const TEST_LIMIT_MS = Number(process.env.MOBILE_TEST_LIMIT_MS || 60_000);

/** Where the code that called `fn` called it. */
function callSite(fn) {
  const prepare = Error.prepareStackTrace;
  Error.prepareStackTrace = (_, sites) => sites;
  const holder = {};
  Error.captureStackTrace(holder, fn);
  const [site] = holder.stack;
  Error.prepareStackTrace = prepare;
  return site;
}

const CALL = "(run, args) => run(...args)";
/**
 * Calls `run` from `site`. node:test reports a test at the line that called
 * it, which would be this file's for every test: a failure then named no file.
 */
function callFrom(site, run, args) {
  const filename = site?.getFileName();
  if (!filename) return run(...args);
  return vm.runInThisContext(CALL, {
    filename,
    lineOffset: site.getLineNumber() - 1,
    columnOffset: site.getColumnNumber() - 1 - CALL.indexOf("run("),
  })(run, args);
}

/** node:test's `run` (`it`, `test`) with the limit, unless a test names its own. */
const withLimit = (run) => {
  const as = (mode) => {
    const declare = (name, options, fn) =>
      callFrom(
        callSite(declare),
        run,
        typeof options === "function"
          ? [name, { timeout: TEST_LIMIT_MS, ...mode }, options]
          : [name, { timeout: TEST_LIMIT_MS, ...mode, ...options }, fn],
      );
    return declare;
  };
  return Object.assign(as({}), {
    only: as({ only: true }),
    skip: as({ skip: true }),
    todo: as({ todo: true }),
  });
};

exports.withLimit = withLimit;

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
  it: withLimit(nodeTest.it),
  test: withLimit(nodeTest.test),
  beforeAll: nodeTest.before,
  afterAll: nodeTest.after,
  beforeEach: nodeTest.beforeEach,
  afterEach: nodeTest.afterEach,
  expect,
});
