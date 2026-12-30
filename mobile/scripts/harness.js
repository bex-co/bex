// The harness of the rendered tests (scripts/*/*-tests.js). A file loads the
// app with `loadApp`, mounts it with `createRoot` and declares its tests with
// `test`. Each test then has a time limit, ends clean and starts clean:
//
// - after it, failed ones too, every root it left mounted is unmounted and
//   every timer it left running is cleared;
// - before it, the adapters are as the file loaded them, so are the
//   containers it named with `resetToLoaded`, and each `onReset` has run.
//
// What a test changes thus never reaches the next one, in any order.
const nodeTest = require("node:test");
const React = require("react");
const testRenderer = require("test-renderer");
const { loadAppWith } = require("./load-app");
const { withLimit } = require("./node-test-setup");

globalThis.IS_REACT_ACT_ENVIRONMENT = true;

exports.test = withLimit(nodeTest.test);

const mounted = new Set();
/** test-renderer's root, unmounted after the test unless the test did. */
exports.createRoot = (options) => {
  const root = testRenderer.createRoot(options);
  mounted.add(root);
  return root;
};

/** Each timer started since the test began, with the function that clears it. */
const running = new Map();
/** Records every timer started from now on with the clock in use now. */
function trackTimers() {
  const clear = globalThis.clearTimeout;
  for (const name of ["setTimeout", "setInterval"]) {
    const start = globalThis[name];
    globalThis[name] = (...args) => {
      const timer = start(...args);
      running.set(timer, clear);
      return timer;
    };
  }
}
trackTimers();
/** Clears every timer started since the test began, as a process that ends. */
function clearTimers() {
  for (const [timer, clear] of running) clear(timer);
  running.clear();
}
exports.clearTimers = clearTimers;

/**
 * Enables node:test's mock timers with the fix Node 22.20.0 made to them
 * (nodejs/node#59479): before it, an interval cleared inside its own callback
 * ran again. rxjs clears its interval that way whenever a scheduled action
 * ends, such as a `timeout` that fired, so on an older Node 22 a later tick
 * threw "executing a cancelled action" where CI's newest Node 22 passed.
 *
 * A real interval that an earlier test left running is cleared too. The
 * mocked clearInterval ignores it, so one that ends itself during a mocked
 * test, as a request's time limit does, repeated for good and the run never
 * exited.
 */
function enableMockTimers(t, options) {
  const clearReal = globalThis.clearInterval;
  t.mock.timers.enable(options);
  if (!options.apis.includes("setInterval")) return;
  const clearMocked = globalThis.clearInterval;
  globalThis.clearInterval = (timer) => {
    clearMocked(timer);
    clearReal(timer);
    if (timer && typeof timer === "object") timer.interval = undefined;
  };
}
exports.enableMockTimers = enableMockTimers;

/**
 * Date and every timer on the mock clock, from `now`. A timeout without a
 * delay fires at the next tick: the mock clock never fires one, and it keeps
 * the others from firing (Apollo arms its poll that way). A timer started on
 * it is cleared with the others.
 */
exports.mockClock = (t, now = Date.now()) => {
  enableMockTimers(t, { apis: ["Date", "setTimeout", "setInterval"], now });
  const mockedTimeout = globalThis.setTimeout;
  globalThis.setTimeout = (callback, delay = 1, ...args) =>
    mockedTimeout(callback, delay, ...args);
  trackTimers();
};

/** The app keeps the first `Math.random` it finds, so that one has to change. */
function chance(t, random) {
  if (Math.random.mock) Math.random.mock.mockImplementation(random);
  else t.mock.method(Math, "random", random);
}
/** The growing waits before another try, without their share of chance. */
exports.evenWaits = (t) => chance(t, () => 0.5);
/** Every other wait is as short as chance makes it, so two loops part. */
exports.unevenWaits = (t) => {
  let last = 0;
  chance(t, () => (last = 1 - last));
};

const NO_CLOCK = { timeZone: null, uses24hourClock: null };
const formats = new Map();
/** How the app writes a time. Like its provider, the same functions each time. */
exports.timeFormatsOf = (language, clock = NO_CLOCK) => {
  const key = JSON.stringify([language, clock]);
  if (!formats.has(key)) {
    const { timeFormats } = require("../src/common/format-util");
    formats.set(key, timeFormats(language, clock));
  }
  return formats.get(key);
};

const loaded = [];
/** Loads the app with `adapters` (module name -> exports) in place of modules. */
exports.loadApp = (adapters) => {
  loadAppWith(adapters);
  loaded.push(adapters);
};

const containers = [];
/** Arrays, Maps and Sets that every test starts with as the file left them. */
exports.resetToLoaded = (...list) => containers.push(...list);

const resets = [];
/** Runs `reset` before every test. */
exports.onReset = (reset) => resets.push(reset);

/** Puts `object`'s own properties back as they are now, when called. */
function keeper(object) {
  const saved = Object.getOwnPropertyDescriptors(object);
  return () => {
    for (const key of Reflect.ownKeys(object))
      if (!(key in saved)) delete object[key];
    Object.defineProperties(object, saved);
  };
}
/** Puts the entries of an Array, a Map or a Set back as they are now, when called. */
function refiller(container) {
  const saved = [...container];
  if (Array.isArray(container))
    return () => container.splice(0, Infinity, ...saved);
  const add =
    container instanceof Map
      ? (entry) => container.set(...entry)
      : (entry) => container.add(entry);
  return () => {
    container.clear();
    saved.forEach(add);
  };
}
const isObject = (value) => value !== null && typeof value === "object";

// Taken when the first test starts: a top-level `before` runs at once.
let restores;
nodeTest.beforeEach(async () => {
  restores ??= [
    ...loaded.flatMap((adapters) =>
      [adapters, ...Object.values(adapters).filter(isObject)].map(keeper),
    ),
    ...containers.map(refiller),
  ];
  running.clear();
  for (const restore of restores) restore();
  for (const reset of resets) await reset();
});
nodeTest.afterEach(async () => {
  for (const root of mounted) await React.act(async () => root.unmount());
  mounted.clear();
  clearTimers();
});
