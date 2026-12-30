// Sign-out: the grant it ends at the issuer and at bex-api, and the next sign-in.
const {
  world,
  DISCOVER,
  SESSION_KEY,
  atBexApi,
  discovery,
  json,
  launched,
  lost,
  network,
  newServer,
  pass,
  preferences,
  resetRoute,
  revocations,
  secure,
  seed,
  settle,
  signInAs,
  signOut,
  signedIn,
  silence,
  storedDiscovery,
  translations,
} = require("./harness");
const { mockClock, test } = require("../harness");
const assert = require("node:assert/strict");
const React = require("react");
const { gql } = require("@apollo/client");

test("the first sign-in after a sign-out asks which account to use, after a restart too", async () => {
  seed({ workspace: null });
  secure.delete(SESSION_KEY);
  const signIn = async (a) => {
    await React.act(async () => void world.auth.signIn());
    assert.equal(await a.finish(), "status of tea-a loaded");
    return world.server.screenHint;
  };
  await launched(async (a) => {
    await a.finish();
    assert.equal(await signIn(a), undefined, "a first sign-in");
    await signOut();
    await a.finish();
  });
  await launched(async (a) => {
    await a.finish();
    assert.equal(await signIn(a), "select_account");
    await signOut();
    await a.finish();
    assert.equal(await signIn(a), "select_account");
  });
});
test("nothing that was read of a workspace is left when the sign-in screen opens", async () => {
  seed();
  await launched(async (a) => {
    await a.finish();
    const {
      apolloClient: { cache },
    } = require("../../src/common/apollo/apollo-client");
    const { authManager } = require("../../src/features/auth/auth-provider");
    cache.writeFragment({
      id: "Service:srv-a",
      fragment: gql`
        fragment Row on Service {
          ownerId
          name
        }
      `,
      data: { __typename: "Service", ownerId: "tea-b", name: "Private item" },
    });
    assert.match(JSON.stringify(cache.extract()), /Private item/);
    let left;
    const stop = authManager.subscribe(() => {
      if (authManager.getState().status === "signedOut")
        left ??= cache.extract();
    });
    await signOut();
    assert.equal(await a.finish(), "redirect /sign-in");
    stop();
    assert.deepEqual(left, {});
  });
});
test("a phone that cannot keep the choice of account still signs out and in", async () => {
  seed({ workspace: null });
  world.storeRefuses = (_, key) => key === "bex.mobile.oauth.choose-account.v1";
  await launched(async (a) => {
    await a.finish();
    const failures = [];
    const press = async (action) => {
      await React.act(
        async () => void action().catch((error) => failures.push(error)),
      );
      return a.finish();
    };
    assert.equal(await press(world.auth.signOut), "redirect /sign-in");
    assert.equal(await press(world.auth.signIn), "status of tea-a loaded");
    assert.deepEqual(failures, []);
    assert.equal(world.server.screenHint, undefined);
  });
});
const atIssuer = (token, path = "/revoke") =>
  `${path} token=${token}&token_type_hint=refresh_token&client_id=bex-mobile`;
const status = (code) => () => new Response(null, { status: code });
test("a sign-out ends the grant, whether or not bex-api takes the access token", async (t) => {
  t.mock.timers.enable({ apis: ["Date"], now: Date.now() });
  for (const [answer, expected] of [
    [204, [atBexApi("access-2")]],
    [401, [atBexApi("access-2"), atIssuer("refresh-2")]],
    [403, [atBexApi("access-2"), atIssuer("refresh-2")]],
    [503, [atBexApi("access-2"), atIssuer("refresh-2")]],
    // The access token ended 15 minutes after the screen that polls nothing.
    ["expired", [atIssuer("refresh-2")]],
  ]) {
    seed();
    world.server.MobileWorkspaceAccess = () =>
      json({ errors: [{ message: "down" }] });
    if (answer !== "expired") world.server["/v1/oauth/revoke"] = status(answer);
    await launched(async (a) => {
      await a.finish();
      if (answer === "expired") t.mock.timers.setTime(Date.now() + 900_000);
      await a.press("Log out");
      assert.equal(await a.finish(), "redirect /sign-in");
      assert.deepEqual(revocations(a), expected, `${answer}`);
      assert.ok(!world.auth.state.unrevoked, `${answer}`);
    });
  }
});
test("a sign-in over a session whose tokens expired ends that one's grant", async (t) => {
  mockClock(t);
  for (const [point, expected] of [
    ["/token", [atIssuer("refresh-1")]],
    // Its rotation was answered, and UserInfo never confirmed it.
    ["/userinfo", [atIssuer("refresh-1"), atIssuer("refresh-2")]],
  ]) {
    seed({ workspace: null });
    world.server[point] = lost;
    await launched(async (a) => {
      await a.finish();
      assert.equal(world.auth.state.status, "expired");
      world.server[point] = newServer()[point];
      t.mock.timers.setTime(Date.now() + 900_000);
      await signInAs(a, "user");
      assert.deepEqual(revocations(a).sort(), expected, point);
    });
  }
});
test("a token answered after the sign-out ends with its refresh token too", async () => {
  seed();
  world.server["/v1/oauth/revoke"] = status(401);
  await launched(async (a) => {
    await a.finish();
    await React.act(async () => void world.auth.retryRestore());
    await settle();
    const [rotation] = world.inFlight.splice(0);
    await signOut();
    await a.finish();
    a.requests.length = 0;
    await React.act(async () => rotation.resolve(world.server["/token"]()));
    await settle();
    await a.finish();
    assert.deepEqual(revocations(a), [
      atBexApi("access-3"),
      atIssuer("refresh-3"),
    ]);
  });
});
test("the revocation endpoint is the issuer's: another origin is refused, none is the usual path", async (t) => {
  mockClock(t);
  // Stored by an earlier version, and an issuer that does not name it.
  seed({ document: storedDiscovery({ revocationEndpoint: undefined }) });
  world.server[DISCOVER] = () =>
    json(discovery({ revocation_endpoint: undefined }));
  world.server["/v1/oauth/revoke"] = status(401);
  await launched(async (a) => {
    assert.equal(await a.finish(), "status of tea-b loaded");
    assert.deepEqual(a.waves, signedIn);
    await signOut();
    await a.finish();
    assert.deepEqual(revocations(a), [
      atBexApi("access-2"),
      atIssuer("refresh-2", "/oauth2/revoke"),
    ]);
  });
  const elsewhere = "https://evil.test/revoke";
  seed({ document: storedDiscovery({ revocationEndpoint: elsewhere }) });
  world.server[DISCOVER] = () =>
    json(discovery({ revocation_endpoint: elsewhere }));
  await launched(async (a) => {
    await a.finish();
    assert.equal(world.auth.state.status, "expired");
    assert.equal(a.count("/token"), 0, "neither document is used");
    const refused = world.auth.signIn().catch((error) => error.code);
    await settle();
    await a.finish();
    assert.equal(await refused, "discovery");
    world.server["/v1/oauth/revoke"] = status(401);
    await signOut();
    await a.finish();
    assert.deepEqual(revocations(a), [
      atBexApi("access-1"),
      atIssuer("refresh-1", "/oauth2/revoke"),
    ]);
  });
});
test("a sign-out the server missed is sent again online, and the sign-in screen says so until then", async (t) => {
  t.after(resetRoute);
  const { signInTitle, signInBody, signInAction, signOutUnconfirmed } =
    translations.auth;
  const plain = `${signInTitle} ${signInBody} ${signInAction}`;
  const noticed = `${signInTitle} ${signInBody} ${signOutUnconfirmed} ${signInAction}`;
  for (const answer of [lost, status(503)]) {
    seed();
    await launched(async (a) => {
      await a.finish();
      world.Screen = require("../../app/sign-in").default;
      await network("offline");
      world.server["/v1/oauth/revoke"] = answer;
      world.server["/revoke"] = answer;
      await signOut();
      assert.equal(a.screen(), plain, "nothing waits for the network");
      const kept = [...secure.values(), ...preferences.values()].join();
      assert.ok(!/access-|refresh-/.test(kept), kept);
      assert.equal(await a.finish(), noticed);

      // Online, and the issuer still does not answer.
      a.requests.length = 0;
      await network("online");
      assert.equal(await a.finish(), noticed);
      await network("offline");
      world.server["/revoke"] = newServer()["/revoke"];
      await network("online");
      assert.equal(await a.finish(), plain);
      const again = atIssuer("refresh-2");
      assert.deepEqual(revocations(a), [again, again]);
      await network("offline");
      await network("online");
      assert.deepEqual(world.inFlight, [], "once is enough");
    });
    resetRoute();
  }
});
test("a revocation the issuer refuses is not sent again, and counts as missed", async () => {
  seed();
  world.server["/v1/oauth/revoke"] = status(401);
  world.server["/revoke"] = status(400);
  await launched(async (a) => {
    await a.finish();
    await signOut();
    await a.finish();
    assert.equal(world.auth.state.unrevoked, true);
    await network("offline");
    await network("online");
    assert.deepEqual(world.inFlight, []);
    assert.equal(world.auth.state.unrevoked, true);
    await a.rebuild();
    assert.equal(
      world.auth.state.unrevoked,
      true,
      "a new activity knows it too",
    );
  });
});
test("a revocation nobody answers gives up after 8 s, and says so", async (t) => {
  mockClock(t);
  seed();
  await launched(async (a) => {
    await a.finish();
    await signOut();
    silence();
    await pass(t, 7_999);
    assert.ok(!world.auth.state.unrevoked);
    await pass(t, 1);
    assert.equal(world.auth.state.status, "signedOut");
    assert.equal(world.auth.state.unrevoked, true);
  });
});
