// A cold start: the requests the app waits for, in order, and where it opens.
const {
  world,
  DISCOVER,
  DISCOVERY_KEY,
  ISSUER,
  OPENING,
  SESSION_KEY,
  access,
  appState,
  html,
  iconFont,
  json,
  launched,
  lost,
  network,
  newServer,
  refused,
  secure,
  seed,
  settle,
  signedIn,
  storedDiscovery,
  storedSession,
  translations,
  watch,
  workspaces,
} = require("./harness");
const { evenWaits, mockClock, test, unevenWaits } = require("../harness");
const assert = require("node:assert/strict");
const React = require("react");

test("a cold start waits four times in a row and a return twice", async () => {
  seed();
  await launched(async (a) => {
    assert.equal(await a.finish(), "status of tea-b loaded");
    assert.deepEqual(a.waves, signedIn);
    assert.equal(a.requests[2].variables, undefined);
    assert.equal(
      a.requests.find(({ name }) => name === "MobileWorkspaceAccess").variables
        .ownerId,
      "tea-b",
    );
    assert.equal(storedSession().refreshToken, "refresh-2");
    // One loading screen the whole way, and never "Restricted".
    assert.deepEqual(a.screens, [
      OPENING,
      "status of tea-b",
      "status of tea-b loaded",
    ]);
    a.waves.length = 0;
    a.screens.length = 0;
    await appState("inactive", "background", "active");
    await a.finish();
    assert.deepEqual(a.waves, [
      ["MobileWorkspaceAccess"],
      ["MobileResourceStatus"],
    ]);
    assert.ok(!a.screens.some((s) => s.includes("Restricted")), a.screens);
  });
});
test("an app that Android builds again in its process opens where it was", async () => {
  seed();
  await launched(async (a) => {
    await a.finish();
    a.waves.length = 0;
    a.screens.length = 0;
    await a.rebuild();
    assert.equal(await a.finish(), "status of tea-b loaded");
    // The session is the one the process holds: no token is asked for.
    assert.deepEqual(a.waves, signedIn.slice(2));
    assert.deepEqual(a.screens, [
      OPENING,
      "status of tea-b",
      "status of tea-b loaded",
    ]);
  });
  // The first start was still waiting for its token: that one is taken up.
  seed();
  await launched(async (a) => {
    await a.rebuild();
    assert.equal(await a.finish(), "status of tea-b loaded");
    assert.deepEqual(a.waves, signedIn);
  });
});
test("an app built again still looks for a session it lost, and still ends a refused one", async (t) => {
  mockClock(t);
  seed();
  world.server["/token"] = lost;
  await launched(async (a) => {
    await a.finish();
    assert.equal(world.auth.state.status, "expired");
    world.server["/token"] = newServer()["/token"];
    await a.rebuild();
    assert.equal(await a.finish(), "status of tea-b loaded");
    // The token runs out, and the server takes no refresh token any more.
    t.mock.timers.setTime(Date.now() + 900_000);
    world.server["/token"] = () => json({ error: "invalid_grant" }, 400);
    a.requests.length = 0;
    await a.rebuild();
    assert.equal(await a.finish(), "redirect /sign-in");
    assert.ok(!a.requests.some(({ name }) => name.startsWith("Mobile")));
    assert.equal(storedSession(), null);
  });
});
test("the icons' font is asked for before the first page, whose icons it would push in later", () => {
  assert.ok(iconFont.asked);
});
test("a launch keeps the discovery document for the next one", async () => {
  seed({ document: null });
  await launched(async (a) => {
    await a.finish();
    assert.deepEqual(a.waves, [[DISCOVER], ["/token"], ...signedIn.slice(1)]);
  });
  assert.equal(secure.get(DISCOVERY_KEY), storedDiscovery());
  await launched(async (a) => {
    assert.equal(await a.finish(), "status of tea-b loaded");
    assert.deepEqual(a.waves, signedIn);
  });
});
test("a first sign-in reads a fresh document, then workspaces and access apart", async () => {
  seed({
    workspace: null,
    document: storedDiscovery({ authorizationEndpoint: `${ISSUER}/old` }),
  });
  secure.delete(SESSION_KEY);
  await launched(async (a) => {
    assert.equal(a.screen(), "redirect /sign-in");
    await React.act(async () => void world.auth.signIn());
    await settle();
    assert.equal(await a.finish(), "status of tea-a loaded");
    assert.equal(world.server.authorizedAt, `${ISSUER}/authorize`);
    assert.deepEqual(a.waves, [
      [DISCOVER],
      ["/token"],
      ["/userinfo"],
      ["MobileWorkspaces"],
      ["MobileViewerCapabilities"],
      ["MobileResourceStatus"],
    ]);
  });
});
test("a saved workspace the person was removed from never shows, and another opens", async () => {
  seed();
  world.server.MobileWorkspaceAccess = () =>
    json({
      data: { ...workspaces("tea-a"), viewerCapabilities: null },
      errors: [refused("FORBIDDEN")],
    });
  await launched(async (a) => {
    assert.equal(await a.finish(), "status of tea-a loaded");
    assert.deepEqual(a.waves.slice(2), [
      ["MobileWorkspaceAccess"],
      ["MobileViewerCapabilities"],
      ["MobileResourceStatus"],
    ]);
    assert.ok(!a.screens.some((s) => s.includes("tea-b")), a.screens);
    assert.ok(!a.screens.some((s) => s.includes("Restricted")), a.screens);
  });
  // A grant for a workspace that is not in the list is worth nothing.
  seed();
  world.server.MobileWorkspaceAccess = () =>
    json({ data: { ...workspaces("tea-a"), ...access() } });
  world.server.MobileViewerCapabilities = () =>
    json({ data: access("denied") });
  await launched(async (a) => {
    assert.match(await a.finish(), /isn't available with your current access/);
    assert.equal(a.count("MobileResourceStatus"), 0);
  });
});
test("a cold start still reaches the unavailable, denied and offline states", async () => {
  seed();
  world.server.MobileWorkspaceAccess = () =>
    json({
      data: { ...workspaces("tea-b"), viewerCapabilities: null },
      errors: [refused("TWO_FACTOR_REQUIRED")],
    });
  await launched(async (a) => {
    assert.match(await a.finish(), /We couldn't check your access/);
    assert.equal(a.count("MobileViewerCapabilities"), 0);
    assert.equal(a.count("MobileResourceStatus"), 0);
    world.server.MobileWorkspaceAccess = newServer().MobileWorkspaceAccess;
    await a.press("Try again");
    assert.equal(await a.finish(), "status of tea-b loaded");
  });

  seed();
  world.server.MobileWorkspaceAccess = () =>
    json({ data: { ...workspaces("tea-b"), ...access("denied") } });
  await launched(async (a) => {
    assert.match(await a.finish(), /isn't available with your current access/);
    assert.equal(a.count("MobileResourceStatus"), 0);
  });

  seed();
  await launched(async (a) => {
    await a.answer();
    await a.answer();
    await network("offline");
    await a.finish();
    assert.match(a.screen(), /Reconnect to check access/);
    assert.equal(a.count("MobileResourceStatus"), 0);
    a.screens.length = 0;
    const mounted = world.stackMounts;
    await network("online");
    assert.equal(a.screen(), OPENING, "the first check, not a restriction");
    assert.equal(await a.finish(), "status of tea-b loaded");
    assert.equal(world.stackMounts, mounted, "the screens stay mounted");
    assert.ok(!a.screens.some((s) => s.includes("Restricted")), a.screens);
  });

  seed();
  world.server.MobileWorkspaceAccess = () =>
    json({ errors: [{ message: "down" }] });
  await launched(async (a) => {
    const screen = await a.finish();
    assert.match(screen, /Try again/);
    assert.match(screen, /Log out/);
  });
});
const READ = "MobileWorkspaceAccess";
const UNREAD = `${translations.workspace.errorTitle} ${translations.workspace.errorBody} Try again Log out`;
test("a start whose connection is cut for two seconds opens by itself", async (t) => {
  mockClock(t);
  evenWaits(t);
  seed();
  world.server[READ] = lost;
  await launched(async (a) => {
    await a.finish();
    await watch(t, a, 2, READ);
    assert.equal(a.screen(), UNREAD);
    world.server[READ] = newServer()[READ];
    await watch(t, a, 2, READ);
    assert.equal(a.screen(), "status of tea-b loaded");
    assert.deepEqual(a.screens, [
      OPENING,
      UNREAD,
      OPENING,
      "status of tea-b",
      "status of tea-b loaded",
    ]);
    // The access came with the workspaces.
    assert.equal(a.count("MobileViewerCapabilities"), 0);
  });
});
test("a server that stays away is asked for the workspaces less and less often, and not by an app nobody uses", async (t) => {
  mockClock(t);
  evenWaits(t);
  seed();
  world.server[READ] = () => json({ errors: [{ message: "down" }] });
  await launched(async (a) => {
    assert.equal(await a.finish(), UNREAD);
    a.screens.length = 0;
    assert.deepEqual(
      await watch(t, a, 100, READ),
      [1, 2, 4, 8, 16, 32, 62, 92],
    );
    assert.deepEqual(a.screens, [UNREAD], "the message stands still");

    for (const [leave, back] of [
      [() => appState("background"), () => appState("active")],
      [() => network("offline"), () => network("online")],
    ]) {
      await leave();
      await a.finish();
      assert.deepEqual(await watch(t, a, 120, READ), []);
      await back();
      const asked = world.inFlight.map(({ name }) => name);
      assert.deepEqual(asked, [READ], "at once, and once");
      assert.equal(await a.finish(), UNREAD);
      unevenWaits(t);
      const { length } = await watch(t, a, 60, READ);
      assert.ok(length <= 7, `one loop, which asked ${length} times`);
      evenWaits(t);
      await a.press("Try again");
      assert.equal(await a.finish(), UNREAD);
    }

    // The waits begin again for whoever taps.
    assert.deepEqual(await watch(t, a, 40, READ), [1, 2, 4, 8, 16, 32]);
    await a.press("Try again");
    assert.equal(a.screen(), OPENING);
    assert.equal(await a.finish(), UNREAD);
    assert.deepEqual(await watch(t, a, 5, READ), [1, 2, 4]);
  });
});
test("a workspace switch keeps its own loading screen until access is known", async () => {
  seed();
  await launched(async (a) => {
    await a.finish();
    a.screens.length = 0;
    await React.act(async () => void world.workspace.switchWorkspace("tea-a"));
    await settle();
    assert.equal(await a.finish(), "status of tea-a loaded");
    assert.deepEqual(
      a.screens.map((s) => s.split(" ").slice(0, 2).join(" ")),
      ["Switching workspace", "status of", "status of"],
    );
  });
});
test("signing out during the combined read discards its answer", async () => {
  seed();
  await launched(async (a) => {
    await a.answer();
    await a.answer();
    const [late] = world.inFlight.splice(0);
    assert.equal(late.name, "MobileWorkspaceAccess");
    await React.act(async () => void world.auth.signOut());
    await settle();
    late.resolve(world.server.MobileWorkspaceAccess());
    await settle();
    assert.equal(a.screen(), "redirect /sign-in");
    assert.ok(!world.inFlight.some(({ name }) => name.startsWith("Mobile")));
    assert.equal(storedSession(), null);
  });
});
test("a stored discovery document that is wrong costs a wait, never the session", async () => {
  const moved = { "/old": () => json({ message: "not found" }, 404) };
  const cases = {
    "not JSON": ["{", {}],
    "not a document": ["[]", {}],
    "another issuer": [
      storedDiscovery({ discoveryDocument: { issuer: "https://evil.test" } }),
      {},
    ],
    "another origin": [
      storedDiscovery({ tokenEndpoint: "https://evil.test/token" }),
      {},
    ],
    "moved token endpoint, JSON 404": [
      storedDiscovery({ tokenEndpoint: `${ISSUER}/old` }),
      moved,
    ],
    "moved token endpoint, HTML 404": [
      storedDiscovery({ tokenEndpoint: `${ISSUER}/old` }),
      { "/old": () => html(404) },
    ],
    "moved token endpoint, no answer": [
      storedDiscovery({ tokenEndpoint: `${ISSUER}/old` }),
      { "/old": lost },
    ],
    "moved UserInfo endpoint, JSON 404": [
      storedDiscovery({ userInfoEndpoint: `${ISSUER}/old` }),
      moved,
    ],
    "moved UserInfo endpoint, HTML 404": [
      storedDiscovery({ userInfoEndpoint: `${ISSUER}/old` }),
      { "/old": () => html(404) },
    ],
  };
  for (const [name, [document, answers]] of Object.entries(cases)) {
    seed({ document });
    Object.assign(world.server, answers);
    await launched(async (a) => {
      assert.equal(await a.finish(), "status of tea-b loaded", name);
      assert.ok(!a.requests.some((r) => r.name.includes("evil")), name);
      assert.equal(a.count("/token"), 1, name);
      assert.equal(storedSession().refreshToken, "refresh-2", name);
      assert.equal(secure.get(DISCOVERY_KEY), storedDiscovery(), name);
    });
  }
});
