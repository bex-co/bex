// Alerts on the phone when a session ends, and when the same account comes back.
const {
  world,
  DISCOVER,
  INSTALLATION_KEY,
  PHONE,
  Platform,
  appState,
  ended,
  html,
  json,
  launched,
  lost,
  network,
  newServer,
  preferences,
  secure,
  seed,
  settle,
  signInAs,
  signOut,
  storedSession,
} = require("./harness");
const { test } = require("../harness");
const assert = require("node:assert/strict");
const React = require("react");

const EARLIER_INSTALLATION_KEY = "bex.notification.installation.v1";
const names = (a) => a.requests.map(({ name }) => name);
test("sign-out ends the phone's alerts in every workspace before it revokes the token", async () => {
  for (const key of [INSTALLATION_KEY, EARLIER_INSTALLATION_KEY]) {
    seed();
    secure.set(key, PHONE);
    await launched(async (a) => {
      await a.finish();
      a.requests.length = 0;
      await signOut();
      // Sign-in is there before the network answered anything.
      assert.equal(a.screen(), "redirect /sign-in");
      assert.equal(storedSession(), null);
      assert.deepEqual(
        world.inFlight.map(({ name }) => name),
        ["MobileRevokeNotificationDeviceSession"],
      );
      await a.finish();
      assert.deepEqual(ended(a), [
        "MobileRevokeNotificationDeviceSession Bearer access-2",
        "/v1/oauth/revoke Bearer access-2",
      ]);
      assert.deepEqual(a.requests[0].variables, {
        deviceId: PHONE,
        sessionId: "session-0000000001",
      });
      assert.deepEqual(world.native, [], "the server's answer is enough");
    });
  }
});
test("sign-out from the workspace error screen ends alerts too", async () => {
  seed();
  secure.set(INSTALLATION_KEY, PHONE);
  world.server.MobileWorkspaceAccess = () =>
    json({ errors: [{ message: "down" }] });
  await launched(async (a) => {
    await a.finish();
    a.requests.length = 0;
    await a.press("Sign out");
    await a.finish();
    assert.deepEqual(names(a), [
      "MobileRevokeNotificationDeviceSession",
      "/v1/oauth/revoke",
    ]);
    assert.ok(!JSON.stringify(a.requests).includes("no-workspace"));
  });
});
test("signed out without a network, the phone stops receiving and a relaunch does not undo it", async () => {
  for (const os of ["ios", "android"]) {
    seed();
    Platform.OS = os;
    world.withNotifications = true;
    await launched(async (a) => {
      await a.finish();
      await React.act(async () => void world.alerts.enable());
      await settle();
      await a.finish();
      assert.equal(world.alerts.state, "enabled");
      assert.ok(world.push.registered);
    });
    // Android has to reach Firebase.
    const waits = os === "android";
    await launched(async (a) => {
      await a.finish();
      assert.ok(world.native.includes("register"), "registers at its start");
      a.requests.length = 0;
      world.server.MobileRevokeNotificationDeviceSession = lost;
      world.server["/v1/oauth/revoke"] = lost;
      await network("offline");
      await signOut();
      assert.equal(a.screen(), "redirect /sign-in");
      await a.finish();
      assert.deepEqual(names(a), [
        "MobileRevokeNotificationDeviceSession",
        "/v1/oauth/revoke",
      ]);
      assert.equal(world.push.registered, waits, os);
    });
    world.native.length = 0;
    await launched(async (a) => {
      await a.finish();
      assert.ok(!world.native.includes("register"), os);
      assert.equal(world.push.registered, waits, os);
      await network("online");
      assert.equal(world.push.registered, false, os);
      world.native.length = 0;
      await network("offline");
      await network("online");
      assert.deepEqual(world.native, [], "once is enough");
    });
    await launched(async (a) => {
      await a.finish();
      assert.deepEqual(world.native, [], os);
      await signInAs(a, "user");
      assert.equal(world.alerts.state, "enabled", os);
      assert.ok(world.push.registered, os);
    });
    world.native.length = 0;
    await launched((a) => a.finish());
    assert.ok(world.native.includes("register"), `${os}: on again at a launch`);
  }
});
/** The phone shows an alert of each workspace, one by itself and one by the app. */
const showAlerts = () => {
  world.shade = new Map([
    ["ntf-a", null],
    ["ntf-b", envelope("ntf-b")],
  ]);
};
const envelope = (notificationId) => ({
  schema: "bex.notification.v1",
  notificationId,
  event: "deploy_failed",
  route: "/services/srv-b",
  subject: "user",
  workspaceId: "tea-b",
  sessionId: "session-0000000001",
});
for (const [when, happens] of Object.entries({
  "a launch": async () => undefined,
  "a workspace switch": async (a) => {
    showAlerts();
    await React.act(async () => void world.workspace.switchWorkspace("tea-a"));
    await settle();
    assert.equal(await a.finish(), "status of tea-a loaded");
  },
  "an unconfirmed access": async (a) => {
    showAlerts();
    world.server.MobileWorkspaceAccess = () =>
      json({ errors: [{ message: "down" }] });
    await appState("inactive", "background", "active");
    assert.match(await a.finish(), /Try again/);
  },
}))
  test(`${when} leaves the alerts the phone shows`, async () => {
    for (const os of ["ios", "android"]) {
      seed();
      Platform.OS = os;
      world.withNotifications = true;
      showAlerts();
      await launched(async (a) => {
        await a.finish();
        await happens(a);
        assert.deepEqual([...world.shade.keys()], ["ntf-a", "ntf-b"], os);
      });
    }
  });
test("shown alerts go when a session ends, and a sign-in leaves them", async () => {
  // The phone never answers: nothing waits for it.
  const dismissed = new Promise(() => undefined);
  for (const os of ["ios", "android"]) {
    seed();
    Platform.OS = os;
    world.server.dismissed = dismissed;
    world.withNotifications = true;
    await launched(async (a) => {
      await a.finish();
      showAlerts();
      await signOut();
      assert.equal(a.screen(), "redirect /sign-in");
      assert.equal(world.shade.size, 0, os);
      await a.finish();
      showAlerts();
      await signInAs(a, "user");
      assert.equal(world.shade.size, 2, os);
    });
    seed();
    Platform.OS = os;
    world.server.dismissed = dismissed;
    world.server["/token"] = () => json({ error: "invalid_grant" }, 400);
    world.withNotifications = true;
    showAlerts();
    await launched(async (a) => {
      assert.equal(await a.finish(), "redirect /sign-in");
      assert.equal(world.shade.size, 0, os);
      world.server["/token"] = newServer()["/token"];
      await signInAs(a, "user");
    });
  }
});
test("on Android, reading an item in the app removes its alert and no other", async () => {
  seed();
  Platform.OS = "android";
  world.withNotifications = true;
  world.server.MobileNotificationInbox = () =>
    json({
      data: {
        notificationInbox: ["ntf-1", "ntf-2", "ntf-3", "ntf-4"].map((id) => ({
          __typename: "PushNotification",
          id,
          event: "deploy_failed",
          title: "Deploy failed",
          body: "web",
          deepLink: "/services/srv-b",
          occurredAt: "2026-12-25T00:00:00Z",
          readAt: null,
        })),
        unreadPushNotificationCount: 4,
      },
    });
  await launched(async (a) => {
    await a.finish();
    world.shade = new Map([
      ["ntf-1", null],
      ["ntf-2", null],
      // Shown while the app was open, under the id Firebase gave the message.
      ["0:1735~1", envelope("ntf-3")],
      ["0:1735~2", envelope("ntf-4")],
      ["ntf-a", null],
      ["0:1735~3", envelope("ntf-b")],
    ]);
    const read = async (id) => {
      await React.act(
        async () =>
          void world.alerts.open(
            world.alerts.items.find((item) => item.id === id),
          ),
      );
      await settle();
    };
    await read("ntf-1");
    await read("ntf-3");
    assert.deepEqual(
      [...world.shade.keys()],
      ["ntf-2", "0:1735~2", "ntf-a", "0:1735~3"],
    );
    await React.act(async () => void world.alerts.markAllRead());
    await settle();
    assert.equal(world.alerts.unread, 0);
    assert.deepEqual([...world.shade.keys()], ["ntf-a", "0:1735~3"]);
    await a.finish();
  });
});
test("an answer that is not a revoke drops the phone's token", async () => {
  for (const answer of [
    () => json({ errors: [{ message: "Cannot query field" }] }, 400),
    () => html(502),
    () => json({}, 401),
    () => json({ data: { revokeNotificationDeviceSession: 0 } }),
  ]) {
    seed();
    secure.set(INSTALLATION_KEY, PHONE);
    world.server.MobileRevokeNotificationDeviceSession = answer;
    await launched(async (a) => {
      await a.finish();
      await signOut();
      await a.finish();
      assert.deepEqual(world.native, ["upload false", "unregister"]);
      assert.equal(a.count("/v1/oauth/revoke"), 1);
    });
  }
});
test("a session refused at start-up stops alerts on the phone and leaves nothing cached", async () => {
  seed();
  secure.set(INSTALLATION_KEY, PHONE);
  for (const key of [
    "bex.notifications.inbox.v1:session-0000000001:tea-b",
    "agent-repo-frequency:tea-b",
    "bex.theme-mode",
  ])
    preferences.set(key, "{}");
  world.server["/token"] = () => json({ error: "invalid_grant" }, 400);
  await launched(async (a) => {
    assert.equal(await a.finish(), "redirect /sign-in");
    assert.deepEqual(names(a).sort(), [DISCOVER, "/token"].sort());
    assert.deepEqual(world.native, ["upload false", "unregister"]);
    assert.deepEqual(
      [...preferences.keys()].sort(),
      // The server was not told, which the next registration has to know.
      ["bex.notifications.unclaimed.v1", "bex.theme-mode"],
    );
  });
});
test("alerts come back with the same account and stay off for another", async () => {
  seed();
  world.withNotifications = true;
  // The flag of the version before, one for the whole phone, and its id.
  preferences.set("bex.notifications.enabled.v1", "1");
  secure.set(EARLIER_INSTALLATION_KEY, PHONE);
  await launched(async (a) => {
    await a.finish();
    assert.equal(world.alerts.state, "enabled", "the upgrade keeps them on");
    assert.ok(!preferences.has("bex.notifications.enabled.v1"));
    const [registered, ...more] = a.requests.filter(
      ({ name }) => name === "MobileRegisterNotificationDeviceSubscription",
    );
    assert.deepEqual(more, []);
    assert.notEqual(registered.variables.deviceId, PHONE);
    assert.equal(secure.get(INSTALLATION_KEY), registered.variables.deviceId);
    assert.ok(!secure.has(EARLIER_INSTALLATION_KEY));
    await React.act(async () => void world.workspace.switchWorkspace("tea-a"));
    await settle();
    await a.finish();
    preferences.set("agent-repo-frequency:tea-a", "{}");
    preferences.set("agent-repo-frequency:tea-b", "{}");
    preferences.set("bex.theme-mode", "dark");

    await signOut();
    await a.finish();
    const left = [...preferences.keys()];
    assert.equal(left.length, 2, left);
    assert.ok(left.includes("bex.theme-mode"));
    assert.match(left.join(), /bex\.notifications\.enabled\.v2:[0-9a-f]{64}/);

    a.requests.length = 0;
    await signInAs(a, "someone-else");
    assert.equal(world.alerts.state, "disabled");
    assert.equal(a.count("MobileRegisterNotificationDeviceSubscription"), 0);
    await signOut();
    await a.finish();

    await signInAs(a, "user");
    assert.equal(world.alerts.state, "enabled", "without a tap");
    assert.equal(a.count("MobileRegisterNotificationDeviceSubscription"), 1);
  });
});
test("a sign-in during the cleanup registers after it and keeps its alerts", async () => {
  seed();
  world.withNotifications = true;
  preferences.set("bex.notifications.enabled.v1", "1");
  await launched(async (a) => {
    await a.finish();
    world.native.length = 0;
    await signOut();
    const [revoke] = world.inFlight.splice(0);
    assert.equal(revoke.name, "MobileRevokeNotificationDeviceSession");
    await signInAs(a, "user");
    assert.deepEqual(world.native, [], "the new session waits its turn");
    await React.act(async () => revoke.reject(new TypeError("lost")));
    await settle();
    await a.finish();
    assert.deepEqual(world.native, [
      "upload false",
      "unregister",
      "register",
      "upload true",
      "upload false",
    ]);
    assert.equal(world.alerts.state, "enabled");
  });
});
test("opting in again after a refused start obtains a token and registers", async () => {
  seed();
  secure.set(INSTALLATION_KEY, PHONE);
  world.withNotifications = true;
  world.server["/token"] = () => json({ error: "invalid_grant" }, 400);
  await launched(async (a) => {
    await a.finish();
    world.server["/token"] = newServer()["/token"];
    await signInAs(a, "user");
    assert.equal(world.alerts.state, "disabled");
    await React.act(async () => void world.alerts.enable());
    await settle();
    await a.finish();
    assert.equal(world.alerts.state, "enabled");
    assert.deepEqual(world.native, [
      "upload false",
      "unregister",
      "register",
      "upload true",
      "upload false",
    ]);
    assert.equal(a.count("MobileRegisterNotificationDeviceSubscription"), 1);
  });
});
