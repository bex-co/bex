// Push registration: Enable, Disable and the phone's token, across starts and workspaces.
const {
  world,
  DISCOVER,
  INSTALLATION_KEY,
  LIMIT,
  PENDING_DROP,
  PHONE,
  Platform,
  REGISTER,
  SESSION_KEY,
  appState,
  chooseLanguage,
  html,
  json,
  launched,
  leaveUnheard,
  lost,
  network,
  nothing,
  pass,
  pausedByEnable,
  preferences,
  receives,
  refused,
  secure,
  seed,
  settle,
  signInAs,
  signOut,
  tapEnable,
  tokenListeners,
  until,
  waitsForToken,
} = require("./harness");
const { mockClock, test } = require("../harness");
const assert = require("node:assert/strict");
const React = require("react");

/** The app registers at each start by itself, and Expo's code never does. */
const registered = { now: true, next: false };
test("alerts that could not be turned on stay off, on the phone and for the account", async () => {
  for (const os of ["ios", "android"])
    for (const refusal of [
      () => json({ errors: [refused("PUSH_DEVICE_SUBJECT_LIMIT")] }),
      () => html(502),
      lost,
    ]) {
      seed();
      Platform.OS = os;
      world.withNotifications = true;
      const accept = world.server[REGISTER];
      await launched(async (a) => {
        await leaveUnheard(a);
        await signInAs(a, "someone-else");
        world.server[REGISTER] = refusal;
        await tapEnable(a);
        assert.equal(world.alerts.state, "error");
        assert.deepEqual(receives(), nothing, os);
      });
      world.native.length = 0;
      await launched(async (a) => {
        await a.finish();
        assert.equal(world.alerts.state, "disabled");
        assert.equal(a.count(REGISTER), 0);
        assert.deepEqual(world.native, []);

        world.server[REGISTER] = accept;
        await tapEnable(a);
        assert.equal(world.alerts.state, "enabled");
        assert.deepEqual(receives(), registered);
      });
    }
});
test("the server hears the app's language with a registration and with every read of the inbox", async () => {
  const INBOX = "MobileNotificationInbox";
  const words = { ja: "デプロイ失敗", de: "Deployment fehlgeschlagen" };
  const asked = (a, name) => {
    const languages = a.requests
      .filter((request) => request.name === name)
      .map(({ variables }) => variables.language);
    a.requests.length = 0;
    return languages;
  };
  seed();
  world.withNotifications = true;
  world.language = "ja";
  world.server[INBOX] = ({ variables }) =>
    json({
      data: {
        notificationInbox: [
          {
            __typename: "PushNotification",
            id: "evt-1",
            event: "DEPLOY_FAILED",
            title: words[variables.language],
            body: "",
            deepLink: "/services/srv-one",
            occurredAt: "2026-12-28T00:00:00Z",
            readAt: null,
          },
        ],
        unreadPushNotificationCount: 1,
      },
    });
  const shown = () => world.alerts.items.map(({ title }) => title);
  await launched(async (a) => {
    await a.finish();
    assert.deepEqual(shown(), [words.ja]);
    assert.deepEqual(new Set(asked(a, INBOX)), new Set(["ja"]));

    // Off on this phone: a new language is read, and registers nothing.
    await chooseLanguage("de");
    await a.finish();
    assert.deepEqual(shown(), [words.de]);
    assert.equal(a.count(REGISTER), 0);
    assert.deepEqual(asked(a, INBOX), ["de"]);
    assert.equal(world.alerts.state, "disabled");

    await tapEnable(a);
    assert.deepEqual(asked(a, REGISTER), ["de"]);
    await chooseLanguage("ja");
    await a.finish();
    assert.equal(world.alerts.state, "enabled");
    assert.deepEqual(asked(a, REGISTER), ["ja"]);
    assert.deepEqual(shown(), [words.ja]);
  });
});
test("a phone that is registered keeps its alerts through a failed repair", async () => {
  seed();
  world.withNotifications = true;
  await launched(async (a) => {
    await leaveUnheard(a);
    await signInAs(a, "someone-else");
    await tapEnable(a);
    assert.equal(world.alerts.state, "enabled");
    const accept = world.server[REGISTER];
    world.server[REGISTER] = () => html(502);
    world.native.length = 0;
    await network("offline");
    await network("online");
    await a.finish();
    assert.equal(world.alerts.state, "error");
    await React.act(async () => void world.workspace.switchWorkspace("tea-a"));
    await settle();
    await a.finish();
    assert.equal(world.alerts.state, "error");
    // Also when the person answers the error with Enable.
    await tapEnable(a);
    assert.equal(world.alerts.state, "error");
    assert.ok(!world.native.includes("unregister"));
    assert.deepEqual(receives(), registered);
    world.server[REGISTER] = accept;
    await tapEnable(a);
    assert.equal(world.alerts.state, "enabled");
  });
});
test("an account that had alerts on gets none until its registration is accepted", async () => {
  seed();
  world.withNotifications = true;
  await launched(async (a) => {
    await leaveUnheard(a);
    const accept = world.server[REGISTER];
    world.server[REGISTER] = () => html(502);
    a.requests.length = 0;
    await signInAs(a, "user");
    assert.equal(world.alerts.state, "error");
    assert.deepEqual(receives(), nothing);
    assert.equal(a.count(REGISTER), 1);

    world.server[REGISTER] = accept;
    await network("offline");
    await network("online");
    await a.finish();
    assert.equal(world.alerts.state, "enabled", "without a tap");
    assert.deepEqual(receives(), registered);
  });
});
test("a registration that a workspace switch cuts off is undone before the next one", async () => {
  for (const subject of ["user", "someone-else"]) {
    seed();
    world.withNotifications = true;
    await launched(async (a) => {
      await leaveUnheard(a);
      let answerToken;
      world.server.expoToken = new Promise(
        (resolve) => (answerToken = resolve),
      );
      await signInAs(a, subject);
      const before = world.workspace.selected.id;
      if (subject !== "user") await tapEnable(a);
      a.requests.length = 0;
      world.native.length = 0;
      await React.act(
        async () =>
          void world.workspace.switchWorkspace(
            before === "tea-a" ? "tea-b" : "tea-a",
          ),
      );
      await settle();
      await a.finish();
      assert.equal(a.count(REGISTER), 0);
      answerToken();
      await settle();
      await a.finish();
      const read = ["upload true", "upload false"];
      const undone = [...read, "upload false", "unregister"];
      if (subject === "user") {
        // On for this account: the next workspace registers.
        assert.deepEqual(world.native, [...undone, "register", ...read]);
        assert.equal(world.alerts.state, "enabled");
        assert.equal(a.count(REGISTER), 1);
      } else {
        assert.deepEqual(world.native, undone);
        assert.equal(world.alerts.state, "disabled");
        assert.equal(a.count(REGISTER), 0);
      }
    });
  }
});
test("an app closed while it registers stops the phone at its next start", async (t) => {
  mockClock(t);
  seed();
  world.withNotifications = true;
  await launched(async (a) => {
    await leaveUnheard(a);
    await signInAs(a, "someone-else");
    await tapEnable();
    await a.answer();
    assert.deepEqual(
      world.inFlight.map(({ name }) => name),
      [REGISTER],
    );
    assert.deepEqual(receives(), registered);
  });
  world.native.length = 0;
  await pass(t, LIMIT);
  assert.deepEqual(world.native, [], "a closed app does nothing");
  await launched(async (a) => {
    await a.finish();
    assert.deepEqual(world.native, DROP);
    assert.deepEqual(receives(), nothing);
    assert.equal(world.alerts.state, "disabled");
  });
});
/** A phone that registered once, whose app holds no session at its start. */
function leftRegistered({ os = "ios", stored } = {}) {
  // As after a reinstall on iOS: the keychain stays, and nothing else does.
  seed({ workspace: null });
  Platform.OS = os;
  world.withNotifications = true;
  secure.set(INSTALLATION_KEY, PHONE);
  world.push.registered = true;
  if (stored === undefined) secure.delete(SESSION_KEY);
  else secure.set(SESSION_KEY, stored);
}
const DROP = ["upload false", "unregister"];
const tokenReplaced = async (a) => {
  await React.act(async () => {
    for (const listener of [...tokenListeners])
      listener({ devicePushToken: "another-token" });
  });
  await settle();
  await a.finish();
};
test("only the app registers the phone: a start whose session is refused leaves that alone", async () => {
  for (const os of ["ios", "android"]) {
    seed();
    Platform.OS = os;
    world.withNotifications = true;
    await launched(async (a) => {
      await a.finish();
      await tapEnable(a);
      assert.equal(world.alerts.state, "enabled");
      assert.deepEqual(receives(), registered, os);
    });
    world.native.length = 0;
    await launched(async (a) => {
      await a.finish();
      assert.equal(a.count(REGISTER), 1, "a start");
      await React.act(
        async () => void world.workspace.switchWorkspace("tea-a"),
      );
      await settle();
      await a.finish();
      assert.equal(a.count(REGISTER), 2, "a workspace switch");
      await tokenReplaced(a);
      assert.equal(a.count(REGISTER), 3, "another token");
      assert.equal(world.alerts.state, "enabled");
      assert.deepEqual(receives(), registered, os);
      assert.ok(!world.native.includes("unregister"), os);
      assert.ok(!world.native.includes("send token"), os);
    });
    world.native.length = 0;
    world.server["/token"] = () => json({ error: "invalid_grant" }, 400);
    await launched(async (a) => {
      assert.equal(await a.finish(), "redirect /sign-in");
      assert.deepEqual(world.native, DROP, os);
      assert.deepEqual(receives(), nothing);
    });
  }
});
test("a phone that keeps Expo's own registration on is registered all the same", async () => {
  seed();
  world.withNotifications = true;
  world.server.setting = (info) => {
    if (!info || !JSON.parse(info).isEnabled) throw new Error("keychain");
  };
  await launched(async (a) => {
    await a.finish();
    await tapEnable(a);
    assert.equal(world.alerts.state, "enabled");
    assert.deepEqual(receives(), { now: true, next: true });

    // A read turns it off as soon as it can, also one that fails.
    world.server.setting = undefined;
    world.server.expoToken = Promise.reject(new TypeError("lost"));
    world.server.expoToken.catch(() => undefined);
    await network("offline");
    await network("online");
    await a.finish();
    assert.equal(world.alerts.state, "error");
    assert.deepEqual(receives(), registered);
  });
});
test("a pending drop is tried at a start without a network and at each return to the app", async () => {
  // Pending beside a session: the app was closed during a registration.
  seed();
  secure.set(INSTALLATION_KEY, PHONE);
  preferences.set(PENDING_DROP, "1");
  world.push.registered = true;
  world.connectivity = "offline";
  for (const name of [DISCOVER, "/token"]) world.server[name] = lost;
  await launched(async (a) => {
    await a.finish();
    assert.equal(world.auth.state.status, "expired");
    assert.deepEqual(world.native, DROP);
    assert.ok(!preferences.has(PENDING_DROP));
    await appState("inactive", "background", "active");
    assert.deepEqual(world.native, DROP, "once is enough");
  });

  for (const os of ["ios", "android"]) {
    leftRegistered({ os });
    world.server.unregister = lost;
    await launched(async (a) => {
      await a.finish();
      assert.equal(preferences.get(PENDING_DROP), "1");
      world.server.unregister = undefined;
      world.native.length = 0;
      await appState("inactive", "background", "active");
      assert.deepEqual(world.native, DROP, os);
      assert.equal(world.push.registered, false);
      assert.ok(!preferences.has(PENDING_DROP));
    });
  }
});
test("a start that finds no session stops the phone, whatever became of the session", async () => {
  for (const [os, state] of [
    ["ios", "online"],
    ["ios", "offline"],
    ["android", "online"],
    ["android", "offline"],
  ])
    for (const [stored, pending] of [
      [undefined, false],
      [undefined, true],
      ["{}", false],
    ]) {
      const when = `${os} ${state} ${stored} ${pending}`;
      leftRegistered({ os, stored });
      if (pending) preferences.set(PENDING_DROP, "1");
      world.connectivity = state;
      await launched(async (a) => {
        assert.equal(await a.finish(), "redirect /sign-in");
        if (os === "android" && state === "offline") {
          // Firebase has to be reached.
          assert.equal(world.push.registered, true);
          world.native.length = 0;
          await network("online");
        }
        assert.deepEqual(world.native, DROP, when);
        assert.deepEqual(receives(), nothing);
      });
      world.native.length = 0;
      await launched(async (a) => {
        await a.finish();
        await appState("inactive", "background", "active");
        assert.deepEqual(world.native, [], when);
      });
    }
});
test("a session the phone could not read stops the phone when it is looked for again", async (t) => {
  mockClock(t);
  for (const again of ["in the app", "at the next start"]) {
    leftRegistered({ stored: "{" });
    await launched(async (a) => {
      await a.finish();
      assert.equal(world.auth.state.status, "expired");
      if (again === "in the app")
        await React.act(async () => void world.auth.retryRestore());
      await a.finish();
    });
    await launched((a) => a.finish());
    assert.equal(world.auth.state.status, "signedOut");
    assert.deepEqual(world.native, DROP, again);
    assert.deepEqual(receives(), nothing);
  }
});
test("a phone that never registered hears nothing of push at a signed-out start", async () => {
  for (const state of ["online", "offline"]) {
    leftRegistered();
    secure.delete(INSTALLATION_KEY);
    world.connectivity = state;
    await launched(async (a) => {
      await a.finish();
      await appState("inactive", "background", "active");
      assert.deepEqual(world.native, [], state);
    });
  }
});
test("an Enable right after a start without a session is not undone by it", async () => {
  leftRegistered();
  let answer;
  world.server.unregister = () => new Promise((resolve) => (answer = resolve));
  await launched(async (a) => {
    await a.finish();
    await signInAs(a, "user");
    await tapEnable(a);
    assert.equal(a.count(REGISTER), 0, "it waits for the drop");
    answer();
    await settle();
    await a.finish();
    assert.equal(world.alerts.state, "enabled");
    assert.equal(a.count(REGISTER), 1);
    assert.deepEqual(receives(), registered);
  });
});
const LIST = "MobileNotificationDeviceSubscriptions";
const UNREGISTER = "MobileUnregisterNotificationDeviceSubscription";
/** The workspaces where bex-api has this phone registered. */
function registrations() {
  const active = new Set();
  const accept = world.server[REGISTER];
  world.server[REGISTER] = (request) => {
    // A token has one active registration.
    active.clear();
    active.add(request.variables.ownerId);
    return accept(request);
  };
  world.server[UNREGISTER] = ({ variables: { ownerId } }) => {
    const held = ownerId ?? [...active][0];
    return json({
      data: { unregisterNotificationDeviceSubscription: active.delete(held) },
    });
  };
  return active;
}
async function tapDisable() {
  await React.act(async () => void world.alerts.disable());
  await settle();
}
test("alerts are not said to be on before this workspace has registered, and Disable ends them wherever they are", async () => {
  for (const [when, happens] of Object.entries({
    "a workspace switch": () =>
      React.act(async () => void world.workspace.switchWorkspace("tea-a")),
    "a reconnect": async () => {
      await network("offline");
      await network("online");
    },
  })) {
    seed();
    world.withNotifications = true;
    await launched(async (a) => {
      const active = registrations();
      await a.finish();
      await tapEnable(a);
      assert.equal(world.alerts.state, "enabled");
      assert.deepEqual([...active], ["tea-b"]);

      await happens();
      await settle();
      await until(a, LIST);
      assert.equal(world.alerts.state, "checking", when);

      a.requests.length = 0;
      await tapDisable();
      await a.finish();
      assert.deepEqual([...active], [], when);
      assert.equal(world.alerts.state, "disabled", when);
      assert.equal(a.count(REGISTER), 0);
    });
    await launched(async (a) => {
      await a.finish();
      assert.equal(world.alerts.state, "disabled", when);
      assert.equal(a.count(REGISTER), 0);
    });
  }
});
test("a Disable that a lost connection meets half-way holds if bex-api took it", async () => {
  for (const taken of [true, false]) {
    seed();
    world.withNotifications = true;
    await launched(async (a) => {
      const active = registrations();
      await a.finish();
      await tapEnable(a);
      a.requests.length = 0;
      await tapDisable();
      const [unregister] = world.inFlight.splice(0);
      assert.equal(unregister.name, UNREGISTER);
      await network("offline");
      await network("online");
      await a.finish();
      assert.equal(
        world.alerts.state,
        "checking",
        "the reconnect waits for it",
      );
      await React.act(async () =>
        taken
          ? unregister.resolve(world.server[UNREGISTER](unregister))
          : unregister.reject(new TypeError("lost")),
      );
      await settle();
      await a.finish();
      assert.deepEqual([...active], taken ? [] : ["tea-b"]);
      assert.equal(world.alerts.state, taken ? "disabled" : "enabled");
      assert.equal(a.count(REGISTER), taken ? 0 : 1);
    });
  }
});
test("a registration from before a reconnect that fails late changes nothing", async () => {
  seed();
  world.withNotifications = true;
  await launched(async (a) => {
    await a.finish();
    await tapEnable(a);
    await network("offline");
    await network("online");
    await until(a, REGISTER);
    const [late] = world.inFlight.splice(0);
    assert.equal(late.name, REGISTER);
    world.server[LIST] = () => json({ errors: [{ message: "down" }] });
    await network("offline");
    await network("online");
    await a.finish();
    assert.equal(world.alerts.state, "error");
    await React.act(async () => late.reject(new TypeError("lost")));
    await settle();
    assert.equal(world.alerts.state, "error");
  });
});
test("the first Enable turns alerts on, though the system pauses the app for it", async () => {
  for (const [os, before, answered] of [
    ["ios", "undetermined", "paused"],
    ["ios", "undetermined", "offline"],
    ["ios", "undetermined", "back"],
    // React Native on Android gives the answer after the return, and
    // expo-notifications says denied before anybody was asked.
    ["android", "denied", "back"],
    ["android", "granted", "back"],
  ]) {
    const when = `${os} ${before} ${answered}`;
    seed();
    Platform.OS = os;
    world.withNotifications = true;
    await launched(async (a) => {
      await a.finish();
      const { answer, back } = await pausedByEnable(a, before);
      if (answered === "offline") await network("offline");
      if (answered !== "back") await answer("granted");
      await back();
      if (answered === "offline") {
        assert.equal(a.count(REGISTER), 0);
        await network("online");
        await a.finish();
      }
      if (answered === "back") {
        assert.equal(world.alerts.state, "enabling", when);
        // Left once more before the answer.
        await appState("background", "active");
        await a.finish();
        await answer("granted");
        await a.finish();
      }
      assert.equal(world.alerts.state, "enabled", when);
      assert.equal(a.count(REGISTER), 1, when);
      assert.deepEqual(receives(), registered);
    });
    await launched(async (a) => {
      await a.finish();
      assert.equal(world.alerts.state, "enabled", when);
    });
  }
});
test("an Enable that the person or bex-api refused after the pause is over", async () => {
  for (const [os, before] of [
    ["ios", "undetermined"],
    ["android", "denied"],
  ])
    for (const [permission, state] of [
      ["denied", "denied"],
      ["granted", "error"],
    ]) {
      seed();
      Platform.OS = os;
      world.withNotifications = true;
      const accept = world.server[REGISTER];
      world.server[REGISTER] = () => html(502);
      await launched(async (a) => {
        await a.finish();
        const { answer, back } = await pausedByEnable(a, before);
        await answer(permission);
        await back();
        assert.equal(world.alerts.state, state, os);
        assert.deepEqual(receives(), nothing);

        // Allowed in the system's settings, and back in the app.
        world.server[REGISTER] = accept;
        world.push.permission = "granted";
        a.requests.length = 0;
        await appState("inactive", "background", "active");
        await a.finish();
        assert.equal(world.alerts.state, "disabled", os);
        assert.equal(a.count(REGISTER), 0);
      });
    }
});
test("an Enable the app is paused for ends with its workspace and its session", async () => {
  const switchTo = async (a, id) => {
    await React.act(async () => void world.workspace.switchWorkspace(id));
    await settle();
    await a.finish();
  };
  for (const [how, leave] of Object.entries({
    "a switch": (a) => switchTo(a, "tea-a"),
    "a switch and back": async (a) => {
      await switchTo(a, "tea-a");
      await switchTo(a, "tea-b");
    },
    "a sign-out": async (a) => {
      await signOut();
      await a.finish();
    },
  }))
    for (const answeredFirst of [true, false]) {
      seed();
      world.withNotifications = true;
      await launched(async (a) => {
        await a.finish();
        const { answer, back } = await pausedByEnable(a, "undetermined");
        if (answeredFirst) await answer("granted");
        await leave(a);
        if (!answeredFirst) await answer("granted");
        await back();
        if (how === "a sign-out") await signInAs(a, "user");
        const there = how === "a switch and back" ? "tea-b" : "tea-a";
        assert.equal(world.workspace.selected.id, there);
        assert.equal(world.alerts.state, "disabled", how);
        assert.equal(a.count(REGISTER), 0, how);
        assert.deepEqual(receives(), nothing);
      });
    }
});
test("one registration reads one token, which the phone reports as a new one", async () => {
  seed();
  world.withNotifications = true;
  await launched(async (a) => {
    await a.finish();
    await tapEnable(a);
  });
  await launched(async (a) => {
    await a.finish();
    a.requests.length = 0;
    await network("offline");
    await network("online");
    await a.finish();
    assert.equal(a.count(REGISTER), 1);
    // The system replaces the token while the app runs.
    await tokenReplaced(a);
    assert.equal(a.count(REGISTER), 2);
  });
});
test("a registration waits until a slow one before it is undone", async (t) => {
  mockClock(t);
  seed();
  world.withNotifications = true;
  await launched(async (a) => {
    await leaveUnheard(a);
    let answerToken;
    world.server.expoToken = new Promise((resolve) => (answerToken = resolve));
    await signInAs(a, "user");
    world.server.expoToken = undefined;
    await React.act(async () => void world.workspace.switchWorkspace("tea-b"));
    await settle();
    await a.finish();
    world.native.length = 0;
    await pass(t, LIMIT);
    await pass(t, LIMIT / 2);
    assert.deepEqual(world.native, []);
    answerToken();
    await settle();
    await a.finish();
    assert.deepEqual(world.native, [
      "upload true",
      "upload false",
      "upload false",
      "unregister",
      "register",
      "upload true",
      "upload false",
    ]);
    assert.deepEqual(receives(), registered);
    assert.equal(world.alerts.state, "enabled");
  });
});
test("a registration that waits for a token is sent only while its session and workspace are open", async () => {
  const sent = {};
  for (const [meanwhile, happens] of Object.entries({
    nothing: async () => undefined,
    "another account": async (a) => {
      await signOut();
      await a.finish();
      await signInAs(a, "someone-else");
    },
    "another workspace": () =>
      React.act(async () => void world.workspace.switchWorkspace("tea-a")),
  })) {
    seed();
    world.withNotifications = true;
    await launched(async (a) => {
      await a.finish();
      await tapEnable(a);
      await network("offline");
      await network("online");
      const userInfo = await waitsForToken(a, REGISTER);
      await happens(a);
      await settle();
      await a.finish();
      userInfo.resolve(json({ sub: "user" }));
      await settle();
      await a.finish();
      sent[meanwhile] = a.requests
        .filter(({ name }) => name === REGISTER)
        .map(({ variables }) => variables.ownerId);
    });
  }
  assert.deepEqual(sent, {
    nothing: ["tea-b"],
    "another account": [],
    "another workspace": ["tea-a"],
  });
});
