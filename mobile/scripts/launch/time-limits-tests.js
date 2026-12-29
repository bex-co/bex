// Requests nobody answers: each ends at its time limit, as a lost connection or an unknown outcome.
const {
  world,
  DISCOVER,
  LIMIT,
  OPENING,
  PENDING_DROP,
  Platform,
  REGISTER,
  SESSION_KEY,
  acceptOverApp,
  beginSignIn,
  ended,
  hold,
  isRefresh,
  launched,
  leaveUnheard,
  lost,
  network,
  nothing,
  pass,
  pausedByEnable,
  preferences,
  receives,
  resetRoute,
  secure,
  seed,
  settle,
  signInAs,
  signOut,
  silence,
  storedSession,
  tapEnable,
  translations,
} = require("./harness");
const { mockClock, test } = require("../harness");
const assert = require("node:assert/strict");
const React = require("react");

test("a query nobody answers ends as a lost connection, sent once, and can be tried again", async (t) => {
  mockClock(t);
  seed();
  await launched(async (a) => {
    const {
      isRetryableNetworkError,
    } = require("../../src/common/apollo/error-policy");
    for (let i = 0; i < 3; i += 1) await a.answer();
    const read = hold("MobileResourceStatus");
    await pass(t, LIMIT - 1);
    assert.equal(a.screen(), "status of tea-b");
    assert.equal(read.signal.aborted, false);
    await pass(t, 1);
    assert.equal(a.screen(), "status of tea-b unavailable");
    assert.ok(
      isRetryableNetworkError(world.resources.error),
      world.resources.error,
    );
    assert.equal(read.signal.aborted, true);
    assert.deepEqual(world.inFlight, [], "nothing was sent again by itself");

    // A slow answer counts up to the last moment, and nothing is left behind.
    await React.act(async () => void world.resources.refetch());
    await settle();
    await pass(t, LIMIT - 1);
    assert.equal(await a.finish(), "status of tea-b loaded");
    await pass(t, LIMIT);
    assert.equal(world.resources.error, undefined);
    assert.equal(a.screen(), "status of tea-b loaded");
  });
});
test("the limit covers the retries of a lost connection, and leaves the caller's abort alone", async (t) => {
  mockClock(t);
  seed();
  await launched(async (a) => {
    await a.finish();
    const { apolloClient } = require("../../src/common/apollo/apollo-client");
    const { MobileWorkspacesDocument } = require("../../src/generated-graphql");
    const ask = (signal) => {
      const asked = { result: undefined };
      void apolloClient
        .query({
          query: MobileWorkspacesDocument,
          context: { fetchOptions: { signal } },
        })
        .then(
          () => (asked.result = "answered"),
          (error) => (asked.result = error.name),
        );
      return asked;
    };
    // Not at the same time as an access check, every 25 s.
    await pass(t, 25_000);
    await a.finish();
    const retried = ask();
    await settle();
    await pass(t, LIMIT - 1_000);
    hold("MobileWorkspaces").reject(new Error("the connection broke"));
    await settle();
    await pass(t, 999);
    hold("MobileWorkspaces");
    assert.equal(retried.result, undefined);
    await pass(t, 1);
    assert.equal(retried.result, "TimeoutError");
    await pass(t, 2_000);
    assert.deepEqual(world.inFlight, [], "no retry after the end");

    const caller = new AbortController();
    const aborted = ask(caller.signal);
    await settle();
    const request = hold("MobileWorkspaces");
    caller.abort();
    await settle();
    assert.equal(request.signal.aborted, true);
    assert.equal(aborted.result, "AbortError");
  });
});
test("a change nobody answers may have been committed: its outcome is unknown, and it is sent once", async (t) => {
  mockClock(t);
  seed();
  const {
    SafeActionExecutor,
  } = require("../../src/components/safe-action/executor");
  await launched(async (a) => {
    await a.finish();
    const { apolloClient } = require("../../src/common/apollo/apollo-client");
    const {
      MobileMarkPushNotificationReadDocument: mutation,
    } = require("../../src/generated-graphql");
    const send = async () => {
      let outcome;
      void new SafeActionExecutor()
        .execute(
          {
            actionId: "restart-service",
            target: { kind: "service", id: "srv-a", label: "a" },
            retryIdentity: "once",
            confirmed: true,
          },
          async () => {
            const variables = { id: "ntf-a", ownerId: "tea-b" };
            return { data: await apolloClient.mutate({ mutation, variables }) };
          },
        )
        .then((result) => (outcome = result));
      await settle();
      return () => outcome;
    };
    const outcome = await send();
    const request = hold("MobileMarkPushNotificationRead");
    await pass(t, LIMIT - 1);
    assert.equal(outcome(), undefined);
    await pass(t, 1);
    assert.equal(outcome().feedback, "timeout-unknown");
    assert.equal(request.signal.aborted, true);

    // The same while it waits for a token: it does not leave the phone later.
    t.mock.timers.setTime(Date.now() + 900_000);
    const waiting = await send();
    const token = silence().find(({ name }) => name === "/token");
    assert.ok(token, "the token had expired");
    await pass(t, LIMIT);
    assert.equal(waiting().feedback, "timeout-unknown");
    token.resolve(world.server["/token"]());
    await settle();
    assert.ok(
      !world.inFlight.some(
        ({ name }) => name === "MobileMarkPushNotificationRead",
      ),
    );
  });
});
test("a launch nobody answers offers to try again, and keeps the session", async (t) => {
  mockClock(t);
  seed();
  await launched(async (a) => {
    assert.deepEqual(
      silence()
        .map(({ name }) => name)
        .sort(),
      [DISCOVER, "/token"],
    );
    await pass(t, LIMIT - 1);
    assert.equal(a.screen(), OPENING);
    await pass(t, 1);
    assert.equal(world.auth.state.status, "expired");
    assert.equal(a.screen(), "redirect /sign-in");
    assert.equal(storedSession().refreshToken, "refresh-1");
    assert.deepEqual(
      world.inFlight,
      [],
      "one wait, not one more for a newer document",
    );
    await React.act(async () => void world.auth.retryRestore());
    await settle();
    assert.equal(await a.finish(), "status of tea-b loaded");
  });
  // UserInfo is asked again with the token it did not answer for.
  seed();
  await launched(async (a) => {
    await a.answer();
    hold("/userinfo");
    await pass(t, LIMIT);
    assert.equal(world.auth.state.status, "expired");
    assert.deepEqual(world.inFlight, []);
    await React.act(async () => void world.auth.retryRestore());
    await settle();
    assert.equal(await a.finish(), "status of tea-b loaded");
    assert.equal(a.count("/token"), 1);
  });
});
test("a rotation answered after the limit is taken up, dropped or revoked, by what happened since", async (t) => {
  mockClock(t);
  const retry = async () => {
    await React.act(async () => void world.auth.retryRestore());
    await settle();
  };
  /** Which tokens the late answer and then a sign-out revoke. */
  const outcome = async (before, after = async () => undefined) => {
    seed();
    return launched(async (a) => {
      const rotation = silence().find(({ name }) => name === "/token");
      const answer = world.server["/token"]();
      await pass(t, LIMIT);
      await before(a);
      a.requests.length = 0;
      await React.act(async () => rotation.resolve(answer));
      await settle();
      await a.finish();
      const late = ended(a);
      await after(a);
      const stored = storedSession()?.refreshToken;
      a.requests.length = 0;
      await signOut();
      await a.finish();
      return { late, stored, signOut: ended(a) };
    });
  };
  const revoke = (token) => `/v1/oauth/revoke Bearer ${token}`;
  // It has spent the refresh token: a second try must not present it again.
  const takenUp = await outcome(
    async () => undefined,
    async (a) => {
      await retry();
      assert.equal(await a.finish(), "status of tea-b loaded");
      assert.ok(!a.requests.some(isRefresh));
    },
  );
  assert.deepEqual(takenUp, {
    late: [],
    stored: "refresh-2",
    signOut: [revoke("access-2")],
  });
  // The app may end before that try: the phone holds the token by then.
  const { stored } = await outcome(async () => undefined);
  assert.equal(stored, "refresh-2");
  // Another try was answered, and maybe confirmed too. To revoke the late token
  // would end that one as well: it is let go.
  for (const confirmed of [true, false]) {
    const letGo = await outcome(async (a) => {
      await retry();
      while (world.inFlight.some(isRefresh)) await a.answer();
      if (confirmed) await a.finish();
      else assert.ok(world.inFlight.some(({ name }) => name === "/userinfo"));
    });
    assert.deepEqual(
      letGo,
      { late: [], stored: "refresh-3", signOut: [revoke("access-3")] },
      `confirmed: ${confirmed}`,
    );
  }
  // Nobody is signed in any more.
  const revoked = await outcome(async (a) => {
    await signOut();
    await a.finish();
  });
  assert.deepEqual(revoked, {
    late: [revoke("access-2")],
    stored: undefined,
    signOut: [],
  });
});
test("a sign-in nobody answers fails, and tokens that come after it are revoked", async (t) => {
  mockClock(t);
  for (const [point, code] of [
    [DISCOVER, "offline"],
    ["/token", "unavailable"],
    ["/userinfo", "unavailable"],
  ]) {
    seed({ workspace: null });
    secure.delete(SESSION_KEY);
    await launched(async (a) => {
      const { result } = await beginSignIn();
      while (!world.inFlight.some(({ name }) => name === point))
        await a.answer();
      const request = hold(point);
      await pass(t, LIMIT);
      assert.equal(await result, code, point);
      assert.equal(world.auth.state.status, "signedOut");
      if (point === "/token")
        await React.act(async () => request.resolve(world.server["/token"]()));
      await settle();
      await a.finish();
      assert.deepEqual(
        ended(a),
        point === DISCOVER ? [] : ["/v1/oauth/revoke Bearer access-2"],
      );
      const again = await beginSignIn();
      assert.equal(await a.finish(), "status of tea-a loaded");
      assert.equal(await again.result, "signed in");
    });
  }
});
test("an accepted invite ends its wait for the list, and says that the list is old", async (t) => {
  mockClock(t);
  t.after(resetRoute);
  await acceptOverApp(["tea-b"], async (a, accept) => {
    await accept();
    await a.answer();
    hold("MobileWorkspaceAccess");
    await pass(t, LIMIT - 1);
    assert.ok(a.screen().includes(translations.invite.accepting));
    await pass(t, 1);
    const shown = a.screen();
    assert.ok(!shown.includes(translations.invite.accepting), shown);
    assert.ok(shown.includes(translations.invite.acceptedTitle), shown);
    assert.ok(shown.includes(translations.invite.refreshFailed), shown);
  });
});
test("a workspace list nobody answers can be tried again, and shows that it is", async (t) => {
  mockClock(t);
  seed();
  await launched(async (a) => {
    for (let i = 0; i < 2; i += 1) await a.answer();
    hold("MobileWorkspaceAccess");
    await pass(t, LIMIT);
    assert.ok(a.screen().startsWith(translations.workspace.errorTitle));
    await a.press("Try again");
    assert.equal(a.screen(), OPENING);
    assert.equal(await a.finish(), "status of tea-b loaded");
  });
});
test("an access check nobody answers leaves its Try again on screen while it repeats", async (t) => {
  mockClock(t);
  seed({ workspace: null });
  await launched(async (a) => {
    for (let i = 0; i < 3; i += 1) await a.answer();
    hold("MobileViewerCapabilities");
    await pass(t, LIMIT);
    const failed = a.screen();
    assert.match(failed, /We couldn't check your access.*Try again/);
    a.screens.length = 0;
    for (let i = 0; i < 60; i += 1) {
      await pass(t, 1_000);
      silence();
      a.screen();
    }
    assert.deepEqual(a.screens, [failed]);
    await a.press("Try again");
    assert.equal(a.screen(), OPENING);
    await a.finish();
    // The press may have met a check that is never answered.
    while (!world.inFlight.length) await pass(t, 1_000);
    assert.equal(await a.finish(), "status of tea-a loaded");
  });
});
test("alerts nobody answers for say so, and a sign-out still stops the phone", async (t) => {
  mockClock(t);
  seed();
  world.withNotifications = true;
  preferences.set("bex.notifications.enabled.v1", "1");
  await launched(async (a) => {
    await a.finish();
    assert.equal(world.alerts.state, "enabled");
    let answerToken;
    world.server.expoToken = new Promise((resolve) => (answerToken = resolve));
    await network("offline");
    await network("online");
    await a.finish();
    a.requests.length = 0;
    world.native.length = 0;
    await pass(t, LIMIT);
    assert.equal(world.alerts.state, "error");

    // The read ends after the sign-out: the phone is told to stop after it.
    world.server.MobileRevokeNotificationDeviceSession = lost;
    await signOut();
    await a.finish();
    assert.deepEqual(world.native, []);
    answerToken();
    await settle();
    assert.deepEqual(world.native, [
      "upload true",
      "upload false",
      "upload false",
      "unregister",
    ]);
    assert.equal(world.push.registered, false);
    assert.equal(a.count("MobileRegisterNotificationDeviceSubscription"), 0);
  });
});
test("alerts nobody answers for while they are turned on stay off", async (t) => {
  mockClock(t);
  for (const waited of [0, 2 * LIMIT]) {
    seed();
    world.withNotifications = true;
    await launched(async (a) => {
      await leaveUnheard(a);
      await signInAs(a, "someone-else");
      let answerToken;
      world.server.expoToken = new Promise(
        (resolve) => (answerToken = resolve),
      );
      await tapEnable(a);
      assert.equal(world.alerts.state, "enabling");
      await pass(t, LIMIT);
      assert.equal(world.alerts.state, "error", "the drop is not waited for");
      await pass(t, waited);
      answerToken();
      await settle();
      if (waited) {
        // Too late for that drop, which stays pending for the next try.
        assert.equal(preferences.get(PENDING_DROP), "1");
        await network("offline");
        await network("online");
        await a.finish();
      }
      assert.deepEqual(receives(), nothing);
      assert.equal(a.count(REGISTER), 1, "the first account's");
      assert.equal(world.alerts.state, waited ? "disabled" : "error");
    });
  }
});
test("an Enable goes by the phone's settings when Android loses the answer", async (t) => {
  mockClock(t);
  for (const [permission, state] of [
    ["granted", "enabled"],
    ["denied", "denied"],
  ]) {
    seed();
    Platform.OS = "android";
    world.withNotifications = true;
    await launched(async (a) => {
      await a.finish();
      const { back } = await pausedByEnable(a, "denied");
      world.push.permission = permission;
      await back();
      assert.equal(world.alerts.state, "enabling");
      await pass(t, LIMIT);
      await a.finish();
      assert.equal(world.alerts.state, state);
    });
  }
});
