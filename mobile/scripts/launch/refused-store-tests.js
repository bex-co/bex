// The phone's secure store refuses: for a moment, for good, and while the
// session it should keep ends (w42-routine/105).
const {
  world,
  PENDING_KEY,
  SESSION_KEY,
  atBexApi,
  beginSignIn,
  json,
  launched,
  newServer,
  pass,
  revocations,
  secure,
  seed,
  settle,
  signOut,
  storedSession,
  translations,
  until,
} = require("./harness");
const { mockClock, test } = require("../harness");
const assert = require("node:assert/strict");
const React = require("react");

/** Twelve tries, with a pause between two of them. */
const PAUSE = 250;
const PAUSES = 11;

const signedOutPhone = () => {
  seed({ workspace: null });
  secure.delete(SESSION_KEY);
};
/** Refuses the `nth` time that this is asked, and never again. */
function refuseOnce(operation, key, nth = 1) {
  let asked = 0;
  world.storeRefuses = (...ask) =>
    ask.join() === [operation, key].join() && ++asked === nth;
  return () => asked;
}
const refuseAll = (operation, key) =>
  (world.storeRefuses = (...ask) => ask.join() === [operation, key].join());
/** Pause by pause: each next one begins only when the one before is over. */
async function pauses(t, count) {
  for (let i = 0; i < count; i += 1) await pass(t, PAUSE);
}
async function refresh() {
  await React.act(async () => void world.auth.retryRestore());
  await settle();
}

test("a store that refuses once ends neither a sign-in nor a session", async (t) => {
  mockClock(t);
  for (const [operation, key] of [
    ["set", PENDING_KEY],
    ["get", PENDING_KEY],
    ["delete", PENDING_KEY],
    ["set", SESSION_KEY],
  ]) {
    signedOutPhone();
    await launched(async (a) => {
      await a.finish();
      const asked = refuseOnce(operation, key);
      const { result } = await beginSignIn();
      await a.finish();
      await pass(t, PAUSE);
      const name = `sign-in: ${operation} ${key}`;
      assert.equal(await a.finish(), "status of tea-a loaded", name);
      assert.equal(await result, "signed in", name);
      assert.ok(asked() > 1, `${name} was asked again`);
      assert.equal(storedSession().accessToken, "access-2", name);
      assert.deepEqual(revocations(a), [], name);
    });
  }
  // A start reads the session, stores the new refresh token, and then both.
  for (const [operation, nth] of [
    ["get", 1],
    ["set", 1],
    ["set", 2],
  ]) {
    seed();
    const asked = refuseOnce(operation, SESSION_KEY, nth);
    await launched(async (a) => {
      await a.finish();
      await pass(t, PAUSE);
      const name = `start: ${operation} ${nth}`;
      assert.equal(await a.finish(), "status of tea-b loaded", name);
      assert.ok(asked() > nth, `${name} was asked again`);
      assert.equal(storedSession().refreshToken, "refresh-2", name);
      assert.deepEqual(revocations(a), [], name);
    });
  }
  // What a Log out has to remove goes too.
  for (const key of [SESSION_KEY, PENDING_KEY]) {
    seed();
    await launched(async (a) => {
      await a.finish();
      secure.set(PENDING_KEY, "a sign-in left open in the browser");
      refuseOnce("delete", key);
      await signOut();
      await pass(t, PAUSE);
      assert.equal(await a.finish(), "redirect /sign-in");
      assert.deepEqual(
        [secure.has(SESSION_KEY), secure.has(PENDING_KEY)],
        [false, false],
      );
    });
  }
});

test("a store that keeps refusing ends the sign-in or the session, and the app says why", async (t) => {
  mockClock(t);
  signedOutPhone();
  await launched(async (a) => {
    await a.finish();
    refuseAll("set", SESSION_KEY);
    const { result } = await beginSignIn();
    let ended = "";
    void result.then((code) => (ended = code));
    await a.finish();
    await pauses(t, PAUSES - 1);
    assert.equal(ended, "", "it still tries");
    await pauses(t, 1);
    await a.finish();
    assert.equal(ended, "storage");
    assert.equal(world.auth.state.status, "signedOut");
    assert.equal(storedSession(), null);
    assert.deepEqual(revocations(a), [atBexApi("access-2")]);
  });
  for (const [name, operation, revoked] of [
    ["a start that cannot read", "get", []],
    ["a refresh that cannot write", "set", [atBexApi("access-2")]],
  ]) {
    seed();
    refuseAll(operation, SESSION_KEY);
    await launched(async (a) => {
      await a.finish();
      // The write that comes before UserInfo's answer, and the last one.
      await pauses(t, 2 * PAUSES);
      assert.equal(await a.finish(), "redirect /sign-in", name);
      assert.deepEqual(
        world.auth.state,
        { status: "signedOut", unsaved: true },
        name,
      );
      assert.equal(storedSession(), null, name);
      assert.deepEqual(revocations(a), revoked, name);
      // The next sign-in takes the words away, and works once the store does.
      world.storeRefuses = undefined;
      const { result } = await beginSignIn();
      assert.ok(!world.auth.state.unsaved, name);
      await a.finish();
      assert.equal(await result, "signed in", name);
      await signOut();
      await a.finish();
      assert.ok(!world.auth.state.unsaved, "the person's own Log out");
    });
  }
});

test("a session that ends while the store refuses it is not stored afterwards", async (t) => {
  mockClock(t);
  const goneAtOnce = async (a, name) => {
    await pass(t, PAUSE);
    assert.equal(storedSession(), null, name);
    assert.deepEqual(world.auth.state, { status: "signedOut" }, name);
    // The store takes everything again: whoever still tries would succeed.
    world.storeRefuses = undefined;
    await pauses(t, PAUSES);
    await a.finish();
    assert.equal(storedSession(), null, name);
  };
  // A Log out, during a sign-in and during a refresh.
  signedOutPhone();
  await launched(async (a) => {
    await a.finish();
    refuseAll("set", SESSION_KEY);
    const { result } = await beginSignIn();
    await a.finish();
    await signOut();
    await goneAtOnce(a, "Log out during a sign-in");
    assert.equal(await result, "cancelled");
    assert.deepEqual(revocations(a), [atBexApi("access-2")]);
  });
  seed();
  await launched(async (a) => {
    await a.finish();
    refuseAll("set", SESSION_KEY);
    await refresh();
    await a.finish();
    await signOut();
    await goneAtOnce(a, "Log out during a refresh");
    assert.ok(revocations(a).includes(atBexApi("access-3")));
  });
  // The person is another one, and the new refresh token is still being stored.
  seed();
  refuseAll("set", SESSION_KEY);
  world.server["/userinfo"] = () => json({ sub: "someone-else" });
  await launched(async (a) => {
    await until(a, "/userinfo");
    await a.finish();
    await goneAtOnce(a, "a refused refresh");
    assert.deepEqual(revocations(a), [atBexApi("access-2")]);
    // Another account.
    world.server["/userinfo"] = newServer()["/userinfo"];
    const { result } = await beginSignIn();
    await a.finish();
    assert.equal(await result, "signed in");
  });
});

test("each way a sign-in can fail has words that are true", () => {
  const {
    AuthFailure,
    signInFailureKey,
  } = require("../../src/features/auth/errors");
  const words = (code) => {
    const key = signInFailureKey(new AuthFailure(code));
    return key && translations.auth[key.replace("auth.", "")];
  };
  assert.equal(words("cancelled"), null);
  assert.equal(words("storage"), translations.auth.signInUnsaved);
  assert.equal(words("expired"), translations.auth.signInExpired);
  // The connection is named only where no answer came.
  for (const code of [
    "offline",
    "replay",
    "unavailable",
    "invalid_response",
    "invalid_redirect",
    "discovery",
  ])
    assert.equal(/connection/.test(words(code)), code === "offline", code);
});
