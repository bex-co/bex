// Enables node:test's mock timers with the fix Node 22.20.0 made to them
// (nodejs/node#59479): before it, an interval cleared inside its own callback
// ran again. rxjs clears its interval that way whenever a scheduled action
// ends, such as a `timeout` that fired, so on an older Node 22 a later tick
// threw "executing a cancelled action" where CI's newest Node 22 passed.
exports.enableMockTimers = function enableMockTimers(t, options) {
  t.mock.timers.enable(options);
  if (!options.apis.includes("setInterval")) return;
  const clearMocked = globalThis.clearInterval;
  globalThis.clearInterval = (timer) => {
    clearMocked(timer);
    if (timer && typeof timer === "object") timer.interval = undefined;
  };
};
