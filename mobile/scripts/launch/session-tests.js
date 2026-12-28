// The session: a refresh and a rotation of its tokens, and what UserInfo confirms.
const {
  world,
  DISCOVER,
  ISSUER,
  access,
  appState,
  ended,
  html,
  json,
  launched,
  lost,
  network,
  newServer,
  seed,
  settle,
  signInAs,
  signOut,
  storedDiscovery,
  storedSession,
  waitsForToken,
  workspaces,
} = require("./harness");
const { test } = require("../harness");
const assert = require("node:assert/strict");
const React = require("react");

test("a refused refresh token signs out at once; any other error keeps the session", async () => {
  seed();
  world.server["/token"] = () => json({ error: "invalid_grant" }, 400);
  await launched(async (a) => {
    assert.equal(await a.finish(), "redirect /sign-in");
    assert.deepEqual(a.waves, [[DISCOVER, "/token"]]);
    assert.equal(storedSession(), null);
  });
  // The endpoint moved, but the old one gave a real answer: no second try.
  seed({ document: storedDiscovery({ tokenEndpoint: `${ISSUER}/old` }) });
  world.server["/old"] = () => json({ error: "invalid_grant" }, 400);
  await launched(async (a) => {
    await a.finish();
    assert.equal(a.count("/token"), 0);
    assert.equal(storedSession(), null);
  });
  for (const answer of [
    () => json({ message: "not found" }, 404),
    () => json({ error: "Not Found" }, 404),
    () => html(503),
    lost,
  ]) {
    seed();
    world.server["/token"] = answer;
    await launched(async (a) => {
      await a.finish();
      assert.equal(world.auth.state.status, "expired");
      assert.equal(a.count("/token"), 1, "the endpoint did not change");
      assert.equal(storedSession().refreshToken, "refresh-1");
      world.server["/token"] = newServer()["/token"];
      await React.act(async () => void world.auth.retryRestore());
      await settle();
      assert.equal(await a.finish(), "status of tea-b loaded");
    });
  }
});
test("a rotated token waits for UserInfo and is not rotated again", async () => {
  for (const answer of [
    () => json({ message: "not found" }, 404),
    () => html(503),
    lost,
  ]) {
    seed();
    world.server["/userinfo"] = answer;
    await launched(async (a) => {
      await a.finish();
      assert.equal(world.auth.state.status, "expired");
      assert.equal(a.count("/token"), 1);
      assert.ok(!a.requests.some(({ name }) => name.startsWith("Mobile")));
      assert.ok(storedSession(), "the session stays");
      world.server["/userinfo"] = newServer()["/userinfo"];
      await React.act(async () => void world.auth.retryRestore());
      await settle();
      assert.equal(await a.finish(), "status of tea-b loaded");
      assert.equal(a.count("/token"), 1);
      assert.equal(storedSession().refreshToken, "refresh-2");
    });
  }
});
test("a rotated token that expired unconfirmed is replaced with its own refresh token", async (t) => {
  t.mock.timers.enable({ apis: ["Date"], now: Date.now() });
  seed();
  world.server["/userinfo"] = () => html(503);
  await launched(async (a) => {
    await a.finish();
    t.mock.timers.setTime(Date.now() + 900_000);
    world.server["/userinfo"] = newServer()["/userinfo"];
    await React.act(async () => void world.auth.retryRestore());
    await settle();
    assert.equal(await a.finish(), "status of tea-b loaded");
    assert.deepEqual(
      a.requests
        .filter(({ name }) => name === "/token")
        .map(({ form }) => form.get("refresh_token")),
      ["refresh-1", "refresh-2"],
    );
    assert.equal(storedSession().refreshToken, "refresh-3");
  });
});
test("another subject from UserInfo ends the session before anything protected", async () => {
  seed();
  world.server["/userinfo"] = () => json({ sub: "someone-else" });
  await launched(async (a) => {
    assert.equal(await a.finish(), "redirect /sign-in");
    assert.ok(!a.requests.some(({ name }) => name.startsWith("Mobile")));
    assert.equal(storedSession(), null);
  });
});
test("signing out during a refresh revokes the new token and keeps none", async () => {
  const confirmed = newServer()["/userinfo"];
  for (const [point, userInfo] of [
    ["/token", confirmed],
    ["/userinfo", confirmed],
    // Unconfirmed, the token never leaves the transport by itself.
    ["/token", lost],
    ["/userinfo", lost],
  ]) {
    seed();
    await launched(async (a) => {
      await a.finish();
      a.requests.length = 0;
      world.server["/userinfo"] = userInfo;
      await React.act(async () => void world.auth.retryRestore());
      await settle();
      if (point === "/userinfo") await a.answer();
      assert.ok(world.inFlight.some(({ name }) => name === point));
      await signOut();
      await a.finish();
      const revoked = ended(a).map((line) => line.split(" ").at(-1));
      assert.ok(revoked.includes("access-3"), `${point}: ${revoked}`);
      assert.equal(a.screen(), "redirect /sign-in");
      assert.equal(storedSession(), null);
      // Nothing held: the next refresh starts from the new session's token.
      a.requests.length = 0;
      await signInAs(a, "user");
      await React.act(async () => void world.auth.retryRestore());
      await settle();
      await a.finish();
      const rotated = a.requests.filter(({ name }) => name === "/token").at(-1);
      assert.equal(rotated.form.get("refresh_token"), "refresh-4");
    });
  }
});
test("a 401 and a lost refresh keep the session, which opens again online", async () => {
  const unauthorized = () =>
    json({ errors: [{ message: "unauthorized" }] }, 401);
  seed();
  await launched(async (a) => {
    await a.finish();
    world.server.MobileWorkspaceAccess = unauthorized;
    world.server["/token"] = lost;
    world.server[DISCOVER] = lost;
    await appState("background", "active");
    await a.finish();
    assert.equal(world.auth.state.status, "expired");
    assert.equal(storedSession().refreshToken, "refresh-2");
    assert.equal(a.count("/v1/oauth/revoke"), 0);
    await network("offline");
    Object.assign(world.server, newServer());
    await network("online");
    assert.equal(await a.finish(), "status of tea-b loaded");
  });
  seed();
  await launched(async (a) => {
    await a.finish();
    world.server.MobileWorkspaceAccess = unauthorized;
    world.server["/token"] = () => json({ error: "invalid_grant" }, 400);
    await appState("background", "active");
    await a.finish();
    assert.equal(world.auth.state.status, "signedOut");
    assert.equal(storedSession(), null);
  });
});
test("a cron run that waits for a token is not sent once its caller gave up", async () => {
  for (const givesUp of [false, true]) {
    seed();
    const grants = access();
    const [view] = grants.viewerCapabilities.grants;
    grants.viewerCapabilities.grants.push({ ...view, action: "can_operate" });
    world.server.MobileWorkspaceAccess = () =>
      json({ data: { ...workspaces("tea-a", "tea-b"), ...grants } });
    world.server.MobileRunCronJob = () => json({ data: { runCronJob: null } });
    await launched(async (a) => {
      await a.finish();
      const { apolloClient } = require("../../src/common/apollo/apollo-client");
      const {
        MobileRunCronJobDocument: mutation,
      } = require("../../src/generated-graphql");
      const caller = new AbortController();
      let result;
      void apolloClient
        .mutate({
          mutation,
          variables: { id: "crn-a" },
          context: { fetchOptions: { signal: caller.signal } },
        })
        .then(
          () => (result = "answered"),
          (error) => (result = error.name),
        );
      await settle();
      const userInfo = await waitsForToken(a, "MobileRunCronJob");
      if (givesUp) caller.abort();
      userInfo.resolve(json({ sub: "user" }));
      await settle();
      await a.finish();
      assert.equal(a.count("MobileRunCronJob"), givesUp ? 0 : 1);
      assert.equal(result, givesUp ? "AbortError" : "answered");
    });
  }
});
