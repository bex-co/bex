// Enables node:test's mock timers with the fix Node 22.20.0 made to them
// (nodejs/node#59479): before it, an interval cleared inside its own callback
// ran again. rxjs clears its interval that way whenever a scheduled action
// ends, such as a `timeout` that fired, so on an older Node 22 a later tick
// threw "executing a cancelled action" where CI's newest Node 22 passed.
//
// A real interval that an earlier test left running is cleared too. The mocked
// clearInterval ignores it, so one that ends itself during a mocked test, as a
// request's time limit does, repeated for good and the run never exited.
exports.enableMockTimers = function enableMockTimers(t, options) {
  const clearReal = globalThis.clearInterval;
  t.mock.timers.enable(options);
  if (!options.apis.includes("setInterval")) return;
  const clearMocked = globalThis.clearInterval;
  globalThis.clearInterval = (timer) => {
    clearMocked(timer);
    clearReal(timer);
    if (timer && typeof timer === "object") timer.interval = undefined;
  };
};
